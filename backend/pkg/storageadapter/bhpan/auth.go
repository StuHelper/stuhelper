package bhpan

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Public RSA encryption key published by the AnyShare/BHpan local sign-in page
// (protocol material, not a service credential).
const defaultLocalPasswordKey = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA4E+eiWRwffhRIPQYvlXU
jf0b3HqCmosiCxbFCYI/gdfDBhrTUzbt3fL3o/gRQQBEPf69vhJMFH2ZMtaJM6oh
E3yQef331liPVM0YvqMOgvoID+zDa1NIZFObSsjOKhvZtv9esO0REeiVEPKNc+Dp
6il3x7TV9VKGEv0+iriNjqv7TGAexo2jVtLm50iVKTju2qmCDG83SnVHzsiNj70M
iviqiLpgz72IxjF+xN4bRw8I5dD0GwwO8kDoJUGWgTds+VckCwdtZA65oui9Osk5
t1a4pg6Xu9+HFcEuqwJTDxATvGAz1/YW0oUisjM0ObKTRDVSfnTYeaBsN6L+M+8g
CwIDAQAB
-----END PUBLIC KEY-----`

var (
	htmlAttrPattern      = regexp.MustCompile(`(?is)\s+([^\s/>="']+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>"']+)))?`)
	scriptTagPattern     = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	escapedPathDelimiter = regexp.MustCompile(`(?i)%(?:23|25|2f|3a|3f|40|5b|5c|5d)`)
)

func resolveLocalPublicKey(override string) (*rsa.PublicKey, error) {
	if strings.TrimSpace(override) == "" {
		key, err := parseLocalPublicKey(defaultLocalPasswordKey)
		if err != nil {
			return nil, ErrProtocol
		}
		return key, nil
	}
	return parseLocalPublicKey(override)
}

func parseLocalPublicKey(raw string) (*rsa.PublicKey, error) {
	trimmed := strings.TrimSpace(raw)
	block, rest := pem.Decode([]byte(trimmed))
	if block == nil || len(bytes.TrimSpace(rest)) != 0 || block.Type != "PUBLIC KEY" {
		return nil, ErrInput
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, ErrInput
	}
	rsaKey, ok := parsed.(*rsa.PublicKey)
	if !ok || rsaKey.N == nil || rsaKey.N.BitLen() < 2048 || rsaKey.E < 3 {
		return nil, ErrInput
	}
	return rsaKey, nil
}

func localOAuthReference(raw string) bool {
	return raw != "" && strings.TrimSpace(raw) == raw && !strings.HasPrefix(raw, "//") && !strings.ContainsAny(raw, "\\#")
}

func (c *Client) localOAuthDestination(u *url.URL) bool {
	schemeOK := u.Scheme == "https" || (c.allowLoopbackForTest && u.Scheme == "http" && isLoopbackHost(u.Hostname()))
	return schemeOK && originOf(u) == c.cloud && u.User == nil && u.Fragment == "" &&
		!strings.HasPrefix(u.Path, "//") && !escapedPathDelimiter.MatchString(u.EscapedPath())
}

func (c *Client) localSigninRedirect(raw string) (*url.URL, error) {
	if !localOAuthReference(raw) {
		return nil, ErrDestination
	}
	if strings.HasPrefix(raw, "/") {
		raw = c.cloud + raw
	}
	dest, err := url.Parse(raw)
	if err != nil || !c.localOAuthDestination(dest) {
		return nil, ErrDestination
	}
	return dest, nil
}

func extractNextData(body []byte) ([]byte, bool) {
	for _, m := range scriptTagPattern.FindAllSubmatch(body, -1) {
		attrs := map[string]string{}
		for _, a := range htmlAttrPattern.FindAllSubmatch(m[1], -1) {
			value := string(a[2])
			if value == "" {
				value = string(a[3])
			}
			if value == "" {
				value = string(a[4])
			}
			attrs[strings.ToLower(string(a[1]))] = html.UnescapeString(value)
		}
		if attrs["id"] == "__NEXT_DATA__" {
			return m[2], true
		}
	}
	return nil, false
}

func hasChallengeValue(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x != ""
	case map[string]any:
		if len(x) == 0 {
			return false
		}
		if en, ok := x["isenable"].(bool); ok {
			return en
		}
		for _, child := range x {
			if hasChallengeValue(child) {
				return true
			}
		}
	}
	return false
}

func localChallengeFields(m map[string]any, captchaEnabled bool, captchaAfter int) ChallengeKind {
	for _, key := range []string{"vcode", "vcodeinfo", "captcha", "needvcode", "need_vcode"} {
		if hasChallengeValue(m[key]) {
			return ChallengeCaptcha
		}
	}
	for _, key := range []string{"dualfactorauthinfo", "dualfactor", "OTP", "otp", "validcode", "enable_otp", "enable_dualfactor", "need_second_auth", "mfa"} {
		if hasChallengeValue(m[key]) {
			return ChallengeMFA
		}
	}
	if count, ok := m["errcnt"].(float64); ok && captchaEnabled && captchaAfter > 0 && count >= float64(captchaAfter) {
		return ChallengeCaptcha
	}
	return ChallengeUnknown
}

func localSigninChallenge(body []byte, captchaEnabled bool, captchaAfter int) ChallengeKind {
	var envelope map[string]any
	if json.Unmarshal(body, &envelope) != nil {
		return ChallengeUnknown
	}
	detail, _ := envelope["detail"].(map[string]any)
	for _, fields := range []map[string]any{envelope, detail} {
		if kind := localChallengeFields(fields, captchaEnabled, captchaAfter); kind != ChallengeUnknown {
			return kind
		}
	}
	code, _ := envelope["code"].(float64)
	switch {
	case code == 401001002 || code == 401001003:
		return ChallengeCaptcha
	case code >= 401001030 && code <= 401001039:
		return ChallengeMFA
	}
	return ChallengeUnknown
}

// LoginLocal authenticates a session client using AnyShare/BHpan's OAuth2 local
// sign-in flow with RSA-PKCS1v15 password encryption and same-origin redirect pinning.
func (c *Client) LoginLocal(ctx context.Context, username, password string) (err error) {
	if c.bearerOnly {
		return ErrInput
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reset()
	defer func() {
		if err != nil {
			c.reset()
		}
	}()
	key := c.localKey
	if key == nil {
		return ErrProtocol
	}
	maxPassword := min(key.Size()-11, 1024)
	if !textOK(username) || len(username) > 128 || password == "" || len(password) > maxPassword {
		return ErrInput
	}
	body, pageHeaders, final, status, err := request(ctx, c.client, "local-login-page", http.MethodGet, c.cloud+"/anyshare/oauth2/login?redirect=%2Fanyshare%2Fzh-cn%2Fportal", "", "", nil)
	if err != nil {
		return err
	}
	if err = responseError("local-login-page", status, pageHeaders, body); err != nil {
		return err
	}
	if originOf(final) != c.cloud || final.Path != "/oauth2/signin" {
		return ErrProtocol
	}
	scriptPayload, ok := extractNextData(body)
	if !ok {
		return ErrProtocol
	}
	var page struct {
		Props struct {
			PageProps struct {
				Challenge string          `json:"challenge"`
				CSRF      string          `json:"csrftoken"`
				Device    json.RawMessage `json:"device"`
				Auth      struct {
					Captcha struct {
						Enabled bool `json:"isenable"`
						After   int  `json:"passwderrcnt"`
					} `json:"vcode_login_config"`
					Factors map[string]bool `json:"dualfactor_auth_server_status"`
				} `json:"authconfig"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(scriptPayload, &page) != nil {
		return ErrProtocol
	}
	p := page.Props.PageProps
	if !textOK(p.Challenge) || p.Challenge != final.Query().Get("login_challenge") || !textOK(p.CSRF) || len(p.Device) == 0 {
		return ErrProtocol
	}
	if p.Auth.Captcha.Enabled && p.Auth.Captcha.After == 0 {
		return challengeError("local-login-page", status, ChallengeCaptcha)
	}
	for _, enabled := range p.Auth.Factors {
		if enabled {
			return challengeError("local-login-page", status, ChallengeMFA)
		}
	}
	//nolint:staticcheck // SA1019: upstream AnyShare/BHpan /oauth2/signin requires RSA-PKCS1v15 password encryption.
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, key, []byte(password))
	if err != nil {
		return ErrInput
	}
	payload := map[string]any{
		"_csrf":     p.CSRF,
		"challenge": p.Challenge,
		"account":   username,
		"password":  base64.StdEncoding.EncodeToString(encrypted),
		"remember":  false,
		"device":    p.Device,
		"vcode":     map[string]string{"id": "", "content": ""},
		"dualfactorauthinfo": map[string]any{
			"validcode": map[string]string{"vcode": ""},
			"OTP":       map[string]string{"OTP": ""},
		},
	}
	encoded, _ := json.Marshal(payload)
	local := *c.client
	local.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	body, loginHeaders, _, status, err := request(ctx, &local, "local-login", http.MethodPost, c.cloud+"/oauth2/signin", "application/json", "", bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	if status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden {
		if ch := localSigninChallenge(body, p.Auth.Captcha.Enabled, p.Auth.Captcha.After); ch != ChallengeUnknown {
			return challengeError("local-login", status, ch)
		}
		return &Error{Operation: "local-login", Status: status, Kind: ErrCredentials}
	}
	if err = responseError("local-login", status, loginHeaders, body); err != nil {
		return err
	}
	var reply struct {
		Redirect string `json:"redirect"`
	}
	if json.Unmarshal(body, &reply) != nil || reply.Redirect == "" {
		if ch := localSigninChallenge(body, p.Auth.Captcha.Enabled, p.Auth.Captcha.After); ch != ChallengeUnknown {
			return challengeError("local-login", status, ch)
		}
		return ErrProtocol
	}
	dest, err := c.localSigninRedirect(reply.Redirect)
	if err != nil {
		return &Error{Operation: "local-callback", Status: status, Kind: err}
	}
	local.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !localOAuthReference(req.Response.Header.Get("Location")) || !c.localOAuthDestination(req.URL) {
			return ErrDestination
		}
		return c.client.CheckRedirect(req, via)
	}
	cbBody, cbHeaders, final, status, err := request(ctx, &local, "local-callback", http.MethodGet, dest.String(), "", "", nil)
	if err != nil {
		return err
	}
	if err = responseError("local-callback", status, cbHeaders, cbBody); err != nil {
		return err
	}
	if originOf(final) != c.cloud || final.Path != "/anyshare/oauth2/login/callback" {
		return ErrSession
	}
	return c.verifySessionLocked(ctx)
}

func (c *Client) verifySessionLocked(ctx context.Context) error {
	base, _ := url.Parse(c.cloud + "/anyshare/")
	var token string
	if c.client.Jar != nil {
		for _, cookie := range c.client.Jar.Cookies(base) {
			if cookie.Name == "client.oauth2_token" {
				token = cookie.Value
			}
		}
	}
	if !textOK(token) {
		return ErrSession
	}
	var roots []Library
	if err := c.json(ctx, c.client, token, "session-verify", http.MethodGet, "/api/efast/v1/owned-doc-lib", nil, &roots); err != nil {
		return err
	}
	if len(roots) == 0 {
		return &Error{Operation: "session-verify", Status: 200, Kind: ErrProtocol}
	}
	for _, root := range roots {
		if !textOK(root.ID) {
			return &Error{Operation: "session-verify", Status: 200, Kind: ErrProtocol}
		}
	}
	c.token = token
	return nil
}

// RefreshSession renews the active OAuth session cookie and updates the bearer token.
func (c *Client) RefreshSession(ctx context.Context) error {
	if c.bearerOnly {
		return ErrInput
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !textOK(c.token) {
		return &Error{Operation: "session-refresh", Status: 0, Kind: ErrSession}
	}
	body, headers, final, status, err := request(ctx, c.client, "session-refresh", http.MethodGet, c.cloud+"/anyshare/oauth2/login/refreshToken", "", "", nil)
	if err != nil {
		return err
	}
	if err = responseError("session-refresh", status, headers, body); err != nil {
		if errors.Is(err, ErrSession) {
			c.reset()
		}
		return err
	}
	if final == nil || originOf(final) != c.cloud || final.Path == "/oauth2/signin" || strings.HasPrefix(final.Path, "/login") {
		c.reset()
		return &Error{Operation: "session-refresh", Status: status, Kind: ErrSession}
	}
	base, _ := url.Parse(c.cloud + "/anyshare/")
	var nextToken string
	if c.client.Jar != nil {
		for _, cookie := range c.client.Jar.Cookies(base) {
			if cookie.Name == "client.oauth2_token" {
				nextToken = cookie.Value
			}
		}
	}
	if !textOK(nextToken) {
		c.reset()
		return &Error{Operation: "session-refresh", Status: status, Kind: ErrSession}
	}
	c.token = nextToken
	var roots []Library
	if err := c.json(ctx, c.client, nextToken, "session-verify", http.MethodGet, "/api/efast/v1/owned-doc-lib", nil, &roots); err != nil {
		if errors.Is(err, ErrSession) {
			c.reset()
		}
		return err
	}
	if len(roots) == 0 {
		return &Error{Operation: "session-verify", Status: 200, Kind: ErrProtocol}
	}
	for _, root := range roots {
		if !textOK(root.ID) {
			return &Error{Operation: "session-verify", Status: 200, Kind: ErrProtocol}
		}
	}
	return nil
}
