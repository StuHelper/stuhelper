package legal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"golang.org/x/text/language"
)

// SupportedLocales are the 8 canonical user locales in sorted order.
var SupportedLocales = []string{
	"ar-EG", "en-US", "es-ES", "fr-FR", "ja-JP", "ko-KR", "ru-RU", "zh-CN",
}

var (
	localeTags = []language.Tag{
		language.MustParse("zh-CN"),
		language.MustParse("en-US"),
		language.MustParse("fr-FR"),
		language.MustParse("ru-RU"),
		language.MustParse("ja-JP"),
		language.MustParse("ko-KR"),
		language.MustParse("es-ES"),
		language.MustParse("ar-EG"),
	}
	localeByIndex = []string{
		"zh-CN", "en-US", "fr-FR", "ru-RU", "ja-JP", "ko-KR", "es-ES", "ar-EG",
	}
	localeMatcher = language.NewMatcher(localeTags)

	mdEngine = goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	htmlSanitizer = func() *bluemonday.Policy {
		p := bluemonday.NewPolicy()
		p.AllowStandardURLs()
		p.AllowRelativeURLs(true)
		p.AllowURLSchemes("https", "mailto")
		p.AllowElements(
			"h1", "h2", "h3", "h4", "h5", "h6",
			"p", "br", "hr",
			"ul", "ol", "li",
			"strong", "b", "em", "i", "del", "s", "code", "pre", "blockquote",
			"table", "thead", "tbody", "tr", "th", "td",
		)
		p.AllowAttrs("id").Matching(regexp.MustCompile(`^[A-Za-z0-9_-]{1,120}$`)).OnElements("h1", "h2", "h3", "h4", "h5", "h6")
		p.AllowAttrs("href").OnElements("a")
		p.AllowAttrs("align").Matching(regexp.MustCompile(`^(left|right|center)$`)).OnElements("th", "td")
		p.RequireNoFollowOnLinks(false)
		p.AddTargetBlankToFullyQualifiedLinks(false)
		return p
	}()

	varPlaceholderPattern = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_]{0,63})\s*\}\}`)
	rawHTMLTagPattern     = regexp.MustCompile(`<(?:/?[a-zA-Z][a-zA-Z0-9-]*)(?:\s[^>]*)?>`)
	unsafeSchemePattern   = regexp.MustCompile(`(?i)\]\(\s*(?:javascript|vbscript|data):`)
)

type LocaleContent struct {
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
	HTML     string `json:"html,omitempty"`
}

type ValidationIssue struct {
	Locale  string `json:"locale,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NegotiateLocale resolves an explicit query locale or Accept-Language header to one of the 8 user locales.
// Returns (resolvedLocale, fellBackToDefault).
func NegotiateLocale(explicit, acceptLanguage string) (string, bool) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		if slices.Contains(SupportedLocales, explicit) {
			return explicit, false
		}
		if tag, err := language.Parse(explicit); err == nil {
			_, idx, conf := localeMatcher.Match(tag)
			if conf != language.No {
				return localeByIndex[idx], false
			}
		}
		return "zh-CN", true
	}
	if strings.TrimSpace(acceptLanguage) != "" {
		if tags, _, err := language.ParseAcceptLanguage(acceptLanguage); err == nil && len(tags) > 0 {
			_, idx, conf := localeMatcher.Match(tags...)
			if conf != language.No {
				return localeByIndex[idx], false
			}
			return "zh-CN", true
		}
	}
	return "zh-CN", false
}

// RenderMarkdown substitutes template variables, converts Markdown to HTML via goldmark,
// and sanitizes the output via bluemonday.
func RenderMarkdown(markdown string, vars map[string]string) (string, []string, error) {
	var missing []string
	expanded := varPlaceholderPattern.ReplaceAllStringFunc(markdown, func(match string) string {
		sub := varPlaceholderPattern.FindStringSubmatch(match)
		if len(sub) != 2 {
			return match
		}
		key := sub[1]
		val, ok := vars[key]
		if !ok {
			if !slices.Contains(missing, key) {
				missing = append(missing, key)
			}
			return match
		}
		return val
	})
	var buf bytes.Buffer
	if err := mdEngine.Convert([]byte(expanded), &buf); err != nil {
		return "", missing, err
	}
	safe := htmlSanitizer.Sanitize(buf.String())
	return safe, missing, nil
}

type digestPayload struct {
	Slug             string                   `json:"slug"`
	Version          string                   `json:"version"`
	EffectiveDate    string                   `json:"effective_date"`
	RequireReread    bool                     `json:"require_reread"`
	VariableSnapshot map[string]string        `json:"variable_snapshot"`
	Translations     map[string]LocaleContent `json:"translations"`
}

// ComputePublicationDigest computes the deterministic SHA-256 digest of a rendered legal document version.
func ComputePublicationDigest(slug, version, effectiveDate string, requireReread bool, vars map[string]string, rendered map[string]LocaleContent) (string, error) {
	if vars == nil {
		vars = map[string]string{}
	}
	payload := digestPayload{
		Slug:             slug,
		Version:          version,
		EffectiveDate:    effectiveDate,
		RequireReread:    requireReread,
		VariableSnapshot: vars,
		Translations:     rendered,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return "", err
	}
	raw := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// ValidateAndRenderAll validates all 8 locales, checks for unsafe raw HTML / schemes / unknown variables,
// renders safe HTML for each locale, and computes the deterministic publication digest.
func ValidateAndRenderAll(
	slug, version, effectiveDate string,
	requireReread bool,
	draft map[string]LocaleContent,
	dbVars map[string]string,
) (rendered map[string]LocaleContent, varSnapshot map[string]string, digest string, issues []ValidationIssue, err error) {
	issues = []ValidationIssue{}
	rendered = make(map[string]LocaleContent, len(SupportedLocales))
	if effectiveDate == "" {
		issues = append(issues, ValidationIssue{Code: "missing_effective_date", Message: "Effective date is required before publishing"})
	}
	allVars := make(map[string]string, len(dbVars)+2)
	for k, v := range dbVars {
		allVars[k] = v
	}
	allVars["document_version"] = version
	allVars["effective_date"] = effectiveDate

	usedVars := map[string]string{}
	for _, loc := range SupportedLocales {
		entry, ok := draft[loc]
		title := strings.TrimSpace(entry.Title)
		md := strings.TrimSpace(entry.Markdown)
		if !ok || title == "" || md == "" {
			issues = append(issues, ValidationIssue{
				Locale:  loc,
				Code:    "missing_locale_content",
				Message: fmt.Sprintf("Locale %s requires both title and markdown content", loc),
			})
			rendered[loc] = LocaleContent{Title: title, Markdown: entry.Markdown}
			continue
		}
		if rawHTMLTagPattern.MatchString(md) {
			issues = append(issues, ValidationIssue{
				Locale:  loc,
				Code:    "raw_html_forbidden",
				Message: fmt.Sprintf("Raw HTML tags are not permitted in %s", loc),
			})
		}
		if unsafeSchemePattern.MatchString(md) {
			issues = append(issues, ValidationIssue{
				Locale:  loc,
				Code:    "unsafe_url_scheme",
				Message: fmt.Sprintf("Unsafe link scheme detected in %s", loc),
			})
		}
		// Record referenced DB variables for variable_snapshot.
		for _, sub := range varPlaceholderPattern.FindAllStringSubmatch(md, -1) {
			if len(sub) == 2 {
				k := sub[1]
				if val, exists := dbVars[k]; exists {
					usedVars[k] = val
				}
			}
		}
		html, missingVars, renderErr := RenderMarkdown(entry.Markdown, allVars)
		if renderErr != nil {
			return nil, nil, "", nil, renderErr
		}
		for _, mv := range missingVars {
			issues = append(issues, ValidationIssue{
				Locale:  loc,
				Code:    "unknown_variable",
				Message: fmt.Sprintf("Unknown variable %q in %s", mv, loc),
			})
		}
		rendered[loc] = LocaleContent{
			Title:    title,
			Markdown: entry.Markdown,
			HTML:     html,
		}
	}
	varSnapshot = usedVars
	digest, err = ComputePublicationDigest(slug, version, effectiveDate, requireReread, varSnapshot, rendered)
	return rendered, varSnapshot, digest, issues, err
}
