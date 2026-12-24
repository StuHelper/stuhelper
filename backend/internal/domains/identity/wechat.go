package identity

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"code.dny.dev/ssrf"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Wechat struct{ client *http.Client }

func (*Wechat) Capability() string            { return "auth.wechat_mp" }
func (*Wechat) Enabled(c appcore.Config) bool { return c.WechatAppID != "" && c.WechatAppSecret != "" }

func (w *Wechat) Register(a *appcore.API) {
	c := a.Config()
	if err := c.ValidateMobile(); err != nil {
		a.FailRegistration(err)
		return
	}
	if c.WechatAPIBase == "" {
		c.WechatAPIBase = appcore.WechatDefaultBase
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if c.WechatAPIBase == appcore.WechatDefaultBase {
		dialer.Control = ssrf.New(ssrf.WithPorts(443)).Safe
	}
	w.client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: dialer.DialContext, IdleConnTimeout: 30 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	policy := appcore.RoutePolicy{Auth: appcore.Public, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Exempt, AllowNoOrigin: true}
	appcore.Register(a, op("POST", "/api/v1/auth/wechat/login", "wechatMiniProgramLogin"), policy, func(ctx context.Context, in *wechatInput) (*output[auth.TokenPair], error) {
		if !w.Enabled(c) {
			return nil, appcore.NotFound()
		}
		openid, err := w.openID(ctx, c, in.Body.Code)
		if err != nil {
			return nil, err
		}
		enabled, err := appcore.GlobalPolicy(ctx, a.Store(), appcore.Registration)
		if err != nil {
			return nil, err
		}
		var pair auth.TokenPair
		err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			uid, err := wechatUser(ctx, tx, openid, in.Body.BindCode, enabled)
			if err != nil {
				return err
			}
			pair, err = (auth.Service{Q: sqlc.New(tx)}).Bearer(ctx, uid, auth.Device{ClientKind: "miniprogram", DeviceLabel: in.Body.DeviceLabel}, pgtype.UUID{})
			return err
		})
		return &output[auth.TokenPair]{pair}, appcore.ResourceError(appcore.TokenError(err))
	})
	member := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Required}
	appcore.Register(a, op("POST", "/api/v1/auth/wechat/bind-code", "createWechatBindCode"), member, func(ctx context.Context, _ *struct{}) (*output[WechatBindCode], error) {
		if !w.Enabled(c) {
			return nil, appcore.NotFound()
		}
		var code string
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			var err error
			code, err = issueCode(ctx, tx, sqlc.IssueExchangeCodeParams{Uid: appcore.Current(ctx).ID, ClientKind: "miniprogram", Purpose: "wechat_bind"}, appcore.UserActiveOnly)
			return err
		})
		return &output[WechatBindCode]{WechatBindCode{BindCode: code, ExpiresIn: 60}}, err
	})
}

type WechatBindCode struct {
	BindCode  string `json:"bind_code"`
	ExpiresIn int    `json:"expires_in"`
}

type wechatInput struct {
	Body struct {
		Code        string `json:"code" minLength:"1" maxLength:"512"`
		BindCode    string `json:"bind_code,omitempty" minLength:"1" maxLength:"256"`
		DeviceLabel string `json:"device_label,omitempty" maxLength:"80"`
	}
}

func (w *Wechat) openID(ctx context.Context, c appcore.Config, code string) (string, error) {
	params := url.Values{"appid": {c.WechatAppID}, "secret": {c.WechatAppSecret}, "js_code": {code}, "grant_type": {"authorization_code"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.WechatAPIBase+"/sns/jscode2session?"+params.Encode(), nil)
	// Never propagate provider URLs (including credentials) or response bodies.
	unavailable := func() error { return appcore.TransientError(ctx, "wechat login", errors.New("provider unavailable")) }
	if err != nil {
		return "", unavailable()
	}
	res, err := w.client.Do(req)
	if err != nil {
		return "", unavailable()
	}
	defer func() { _ = res.Body.Close() }()
	var body struct {
		OpenID string `json:"openid"`
		Error  int    `json:"errcode"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body) != nil || body.Error == -1 {
		return "", unavailable()
	}
	if body.Error != 0 || strings.TrimSpace(body.OpenID) == "" {
		return "", appcore.TokenError(auth.ErrInvalidCredentials)
	}
	return body.OpenID, nil
}

func wechatUser(ctx context.Context, tx pgx.Tx, openid, bindCode string, registration bool) (string, error) {
	q := sqlc.New(tx)
	if bindCode != "" {
		uid, err := consumeCode(ctx, q, sqlc.ConsumeExchangeCodeParams{Purpose: "wechat_bind", ClientKind: "miniprogram", CodeHash: auth.Digest(bindCode)})
		if err != nil {
			return "", err
		}
		if err = appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
			return "", err
		}
		return uid, q.BindWechat(ctx, sqlc.BindWechatParams{Uid: uid, Subject: openid})
	}
	row, err := q.FindIdentity(ctx, sqlc.FindIdentityParams{Issuer: "wechat_mp", Subject: openid})
	if errors.Is(err, pgx.ErrNoRows) {
		if !registration {
			return "", appcore.Forbidden()
		}
		id, err := InsertOIDCUser(ctx, tx, q, "wechat_mp", openid, OIDCProfile{})
		return id.String(), err
	}
	if err != nil {
		return "", err
	}
	if !row.Enabled.Bool {
		return "", appcore.Forbidden()
	}
	return row.ID.String(), nil
}
