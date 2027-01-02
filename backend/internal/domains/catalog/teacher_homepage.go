package catalog

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/gabriel-vasile/mimetype"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	homepageMaxPortraitBytes  = attachment.TeacherHomepagePhotoMax // 2 MiB
	homepageMaxPortraitDim    = 4096
	homepageMaxPortraitPixels = 8_388_608

	homepageMaxBodyImageBytes  = 20 << 20 // 20 MiB
	homepageMaxBodyImageDim    = 8192
	homepageMaxBodyImagePixels = 16_777_216

	homepageMaskedPlaceholder = "***"
)

var (
	homepageHTMLPolicyOnce sync.Once
	homepageHTMLPolicy     *bluemonday.Policy

	domainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	sha256HexRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// Keep contact and URL delimiters (notably /, |, & and =) out of the
	// local part. A preceding phone must remain a separate match.
	emailMaskRe  = regexp.MustCompile(`(?i)[a-z0-9._%'+-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
	phoneLabelRe = regexp.MustCompile(`(?i)(?:电话|手机|致电|传真|tel(?:ephone)?|phone|fax)[\s\p{Zs}:：.]*$`)
	// Match a whole web address before the phone alternative can see a numeric path.
	phoneMaskRe = regexp.MustCompile(`(?i)https?://[a-z0-9._~:/?#\[\]@!$&()*+;=%-]+|\+?\(?[0-9][0-9\p{Zs}\t().-]{5,}[0-9]`)
)

func getHomepageHTMLPolicy() *bluemonday.Policy {
	homepageHTMLPolicyOnce.Do(func() {
		p := bluemonday.NewPolicy()
		p.AllowElements("p", "br", "ul", "ol", "li", "h2", "h3", "h4", "strong", "b", "em", "i", "blockquote", "code", "pre", "hr", "span", "div")
		p.AllowAttrs("href").OnElements("a")
		p.AllowURLSchemes("https")
		p.RequireParseableURLs(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		p.RequireNoFollowOnLinks(true)
		p.AddSpaceWhenStrippingTag(true)
		homepageHTMLPolicy = p
	})
	return homepageHTMLPolicy
}

func sanitizeHomepageHTML(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return strings.TrimSpace(getHomepageHTMLPolicy().Sanitize(trimmed))
}

// Mask emails first, then phones outside emails so numeric local parts stay classified as emails.
func maskContactsText(value string, hidden map[string]bool, reveal bool, available *bool) string {
	if value == "" {
		return ""
	}
	var out strings.Builder
	pos := 0
	apply := func(kind string, start, end int) {
		if !hidden[kind] {
			*available = true
		}
		if !reveal || hidden[kind] {
			out.WriteString(value[pos:start])
			out.WriteString(homepageMaskedPlaceholder)
			pos = end
		}
	}
	scanPhones := func(start, end int) {
		for _, m := range phoneMaskRe.FindAllStringIndex(value[start:end], -1) {
			match := value[start+m[0] : start+m[1]]
			if strings.Contains(match, "://") {
				continue
			}
			if len(match) == 8 && (strings.HasPrefix(match, "19") || strings.HasPrefix(match, "20")) {
				if _, err := time.Parse("20060102", match); err == nil && !phoneLabelRe.MatchString(value[:start+m[0]]) {
					continue
				}
			}
			apply("phone", start+m[0], start+m[1])
		}
	}
	emailEnd := 0
	for _, m := range emailMaskRe.FindAllStringIndex(value, -1) {
		scanPhones(emailEnd, m[0])
		apply("email", m[0], m[1])
		emailEnd = m[1]
	}
	scanPhones(emailEnd, len(value))
	if pos == 0 {
		return value
	}
	out.WriteString(value[pos:])
	return out.String()
}

// Only withhold explicit contact links (mailto:/tel:) or URLs containing an email address;
// never run phone regexes over https URLs where 7-8 digit dates or staff IDs are routine.
func maskContactLink(raw string, hidden map[string]bool, reveal bool, available *bool) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	lower := strings.ToLower(trimmed)
	isEmail := strings.HasPrefix(lower, "mailto:") || emailMaskRe.MatchString(trimmed)
	if !isEmail {
		if unescaped, err := url.QueryUnescape(trimmed); err == nil && emailMaskRe.MatchString(unescaped) {
			isEmail = true
		}
	}
	isPhone := strings.HasPrefix(lower, "tel:")
	if isEmail && hidden["email"] || isPhone && hidden["phone"] {
		return ""
	}
	if isEmail || isPhone {
		*available = true
		if !reveal {
			return ""
		}
	}
	return raw
}

func maskContactsHTML(value string, hidden map[string]bool, reveal bool, available *bool) string {
	if value == "" {
		return ""
	}
	roots, err := html.ParseFragment(strings.NewReader(value), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return maskContactsText(value, hidden, reveal, available)
	}
	changed := false
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			if masked := maskContactsText(n.Data, hidden, reveal, available); masked != n.Data {
				n.Data = masked
				changed = true
			}
			return
		}
		if n.Type != html.ElementNode {
			return
		}
		if n.DataAtom == atom.A {
			for i := range n.Attr {
				if n.Attr[i].Key == "href" {
					if link := maskContactLink(n.Attr[i].Val, hidden, reveal, available); link != n.Attr[i].Val {
						n.Attr[i].Val = link
						changed = true
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	for _, root := range roots {
		visit(root)
	}
	if !changed {
		return value
	}
	var buf strings.Builder
	for _, root := range roots {
		if err := html.Render(&buf, root); err != nil {
			return homepageMaskedPlaceholder
		}
	}
	return buf.String()
}

func homepageDisplayRevision(sourceDigest string, ctrlRev, allowlistRev int32) int32 {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", sourceDigest, ctrlRev, allowlistRev)))
	return int32(binary.BigEndian.Uint32(digest[:4])%2147483647) + 1
}

func normalizeHomepageLabelKey(label string) string {
	s := norm.NFKC.String(strings.TrimSpace(label))
	s = strings.TrimRight(s, ":：")
	return cases.Fold().String(strings.Join(strings.Fields(s), " "))
}

type HomepageFieldSelector struct {
	Field string `json:"field" enum:"name,position,education,degree,discipline,biography,research,email,phone,office_location,hire_date,supervisors,photo,fields,sections"`
	Label string `json:"label,omitempty" maxLength:"160"`
}

type HomepageFieldOverride struct {
	Text        *string                           `json:"text,omitempty" maxLength:"32000"`
	Supervisors *[]string                         `json:"supervisors,omitempty" maxItems:"4"`
	Fields      *[]appcore.TeacherHomepageField   `json:"fields,omitempty" maxItems:"128"`
	Sections    *[]appcore.TeacherHomepageSection `json:"sections,omitempty" maxItems:"64"`
}

type HomepageFieldRule struct {
	Field    HomepageFieldSelector  `json:"field"`
	Hidden   bool                   `json:"hidden"`
	Override *HomepageFieldOverride `json:"override,omitempty"`
}

type HomepagePhotoInfo struct {
	URL    string `json:"url"`
	Width  int32  `json:"width"`
	Height int32  `json:"height"`
}

type HomepageBodyMediaItem struct {
	ID           string `json:"id" format:"uuid"`
	Kind         string `json:"kind" enum:"image,video,attachment"`
	Field        string `json:"field" enum:"biography,research,sections"`
	SectionTitle string `json:"section_title,omitempty"`
	Title        string `json:"title,omitempty"`
	LinkURL      string `json:"link_url"`
	AssetURL     string `json:"asset_url,omitempty"`
	Width        *int32 `json:"width,omitempty"`
	Height       *int32 `json:"height,omitempty"`
}

type TeacherHomepageProfileView struct {
	SourceURL      string                           `json:"source_url,omitempty"`
	Name           string                           `json:"name,omitempty"`
	Unit           string                           `json:"unit,omitempty"`
	Position       string                           `json:"position,omitempty"`
	Education      string                           `json:"education,omitempty"`
	Degree         string                           `json:"degree,omitempty"`
	Discipline     string                           `json:"discipline,omitempty"`
	Email          string                           `json:"email,omitempty"`
	Phone          string                           `json:"phone,omitempty"`
	OfficeLocation string                           `json:"office_location,omitempty"`
	HireDate       string                           `json:"hire_date,omitempty"`
	BiographyHTML  string                           `json:"biography_html,omitempty"`
	ResearchHTML   string                           `json:"research_html,omitempty"`
	Supervisors    []string                         `json:"supervisors" nullable:"false"`
	ExtraFields    []appcore.TeacherHomepageField   `json:"extra_fields" nullable:"false"`
	Sections       []appcore.TeacherHomepageSection `json:"sections" nullable:"false"`
	Photo          *HomepagePhotoInfo               `json:"photo,omitempty"`
	BodyMedia      []HomepageBodyMediaItem          `json:"body_media" nullable:"false"`
	FetchedAt      *time.Time                       `json:"fetched_at,omitempty"`
}

type TeacherHomepagePublicResponse struct {
	TeacherID         string                      `json:"teacher_id" format:"uuid"`
	TeacherShortCode  string                      `json:"teacher_short_code"`
	PageVisibility    string                      `json:"page_visibility" enum:"visible,hidden,stopped"`
	ContactsAvailable bool                        `json:"contacts_available"`
	ContactsRevealed  bool                        `json:"contacts_revealed"`
	CanManage         bool                        `json:"can_manage"`
	Profile           *TeacherHomepageProfileView `json:"profile,omitempty"`
}

var homepageScalarFields = []string{
	"name", "position", "education", "degree", "discipline",
	"biography", "research", "email", "phone", "office_location", "hire_date",
}

var homepageDefaultSectionLabels = []string{
	"个人简介", "简介", "Biography", "Introduction", "Profile",
	"研究方向", "研究领域", "研究兴趣", "Research interests", "Research directions", "Research",
	"科研成果", "学术成果", "科研项目", "Research projects", "Research achievements",
	"论文", "代表性论文", "论著", "著作", "Publications", "Papers", "Books",
	"专利", "知识产权", "Patents",
	"教学课程", "教学工作", "Teaching", "Courses", "Teaching achievements",
	"招生信息", "招生与指导", "Admissions", "Supervision",
	"获奖荣誉", "荣誉称号", "Awards", "Honors",
	"社会兼职", "学术兼职", "Academic service",
	"教育经历", "工作经历", "Education", "Experience", "Work experience",
	"联系方式", "其他联系方式", "Contact details", "Other contact information",
}

var homepageDefaultExtraLabels = []string{
	"联系方式", "其他联系方式", "邮箱", "电子邮箱", "电话", "办公电话", "办公地点", "办公地址",
	"Email", "E-mail", "Phone", "Contact details",
	"研究方向", "研究领域", "Research interests",
	"社会兼职", "学术兼职", "Academic service",
	"教育经历", "工作经历", "Education", "Experience",
	"所属院系", "所在单位", "职称", "个人主页", "Department", "Title", "Homepage",
}

var homepageContactLabelAliases = map[string]string{
	"邮箱": "email", "电子邮箱": "email", "电子邮件": "email", "e-mail": "email", "email": "email", "email address": "email",
	"电话": "phone", "联系电话": "phone", "办公电话": "phone", "手机": "phone", "phone": "phone", "telephone": "phone", "tel": "phone",
	"联系方式": "contact", "其他联系方式": "contact", "contact": "contact", "contact details": "contact", "other contact information": "contact",
	"办公室": "office_location", "办公地点": "office_location", "办公地址": "office_location",
	"office": "office_location", "office address": "office_location", "office location": "office_location",
}

func defaultHomepageAllowedFields() []HomepageFieldSelector {
	out := make([]HomepageFieldSelector, 0, len(homepageScalarFields)+len(homepageDefaultSectionLabels)+len(homepageDefaultExtraLabels)+2)
	for _, f := range homepageScalarFields {
		out = append(out, HomepageFieldSelector{Field: f})
	}
	out = append(out, HomepageFieldSelector{Field: "supervisors"}, HomepageFieldSelector{Field: "photo"})
	for _, label := range homepageDefaultSectionLabels {
		out = append(out, HomepageFieldSelector{Field: "sections", Label: label})
	}
	for _, label := range homepageDefaultExtraLabels {
		out = append(out, HomepageFieldSelector{Field: "fields", Label: label})
	}
	return out
}

func normalizeDomain(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t\r\n/:@?#[]") {
		return "", ErrInvalid
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", ErrInvalid
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", ErrInvalid
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", ErrInvalid
	}
	for _, lbl := range labels {
		if !domainLabelRe.MatchString(lbl) {
			return "", ErrInvalid
		}
	}
	return host, nil
}

func normalizeAllowedDomains(domains []string) ([]string, error) {
	if len(domains) > 64 {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(domains))
	for _, raw := range domains {
		d, err := normalizeDomain(raw)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out, nil
}

func normalizeExcludedSHA256s(items []string) ([]string, error) {
	if len(items) > 200 {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(items))
	for _, raw := range items {
		h := strings.ToLower(strings.TrimSpace(raw))
		if !sha256HexRe.MatchString(h) {
			return nil, ErrInvalid
		}
		if !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	slices.Sort(out)
	return out, nil
}

func hostMatchesAllowedDomains(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" || len(allowed) == 0 {
		return false
	}
	for _, d := range allowed {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func validateHTTPSURLForDomains(rawURL string, allowed []string, maxLen int) (string, error) {
	s := strings.TrimSpace(rawURL)
	if s == "" || len(s) > maxLen || strings.ContainsAny(s, " \t\r\n") {
		return "", ErrInvalid
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", ErrInvalid
	}
	host, err := normalizeDomain(u.Hostname())
	if err != nil {
		return "", ErrInvalid
	}
	if port := u.Port(); port != "" && port != "443" {
		return "", ErrInvalid
	}
	if !hostMatchesAllowedDomains(host, allowed) {
		return "", ErrInvalid
	}
	return s, nil
}

func normalizeFieldSelectors(fields []HomepageFieldSelector) ([]HomepageFieldSelector, error) {
	if len(fields) > 256 {
		return nil, ErrInvalid
	}
	seen := make(map[HomepageFieldSelector]bool, len(fields))
	out := make([]HomepageFieldSelector, 0, len(fields))
	for _, f := range fields {
		if !validHomepageFieldName(f.Field) {
			return nil, ErrInvalid
		}
		dynamic := f.Field == "fields" || f.Field == "sections"
		label := strings.TrimSpace(f.Label)
		if dynamic && (label == "" || utf8.RuneCountInString(label) > 160) {
			return nil, ErrInvalid
		}
		if !dynamic && label != "" {
			return nil, ErrInvalid
		}
		key := HomepageFieldSelector{Field: f.Field, Label: normalizeHomepageLabelKey(label)}
		if seen[key] {
			return nil, ErrInvalid
		}
		seen[key] = true
		out = append(out, HomepageFieldSelector{Field: f.Field, Label: label})
	}
	return out, nil
}

func validHomepageFieldName(field string) bool {
	if slices.Contains(homepageScalarFields, field) {
		return true
	}
	return field == "supervisors" || field == "photo" || field == "fields" || field == "sections"
}

func normalizeFieldRules(rules []HomepageFieldRule) ([]HomepageFieldRule, error) {
	if len(rules) > 256 {
		return nil, ErrInvalid
	}
	seen := make(map[HomepageFieldSelector]bool, len(rules))
	out := make([]HomepageFieldRule, 0, len(rules))
	for _, r := range rules {
		if !validHomepageFieldName(r.Field.Field) {
			return nil, ErrInvalid
		}
		dynamic := r.Field.Field == "fields" || r.Field.Field == "sections"
		label := strings.TrimSpace(r.Field.Label)
		if !dynamic && label != "" {
			return nil, ErrInvalid
		}
		if utf8.RuneCountInString(label) > 160 {
			return nil, ErrInvalid
		}
		if !r.Hidden && r.Override == nil {
			return nil, ErrInvalid
		}
		key := HomepageFieldSelector{Field: r.Field.Field, Label: normalizeHomepageLabelKey(label)}
		if seen[key] {
			return nil, ErrInvalid
		}
		seen[key] = true

		cleaned := HomepageFieldRule{
			Field:  HomepageFieldSelector{Field: r.Field.Field, Label: label},
			Hidden: r.Hidden,
		}
		if r.Override != nil {
			ov, err := normalizeFieldOverride(cleaned.Field, *r.Override)
			if err != nil {
				return nil, err
			}
			cleaned.Override = &ov
		}
		out = append(out, cleaned)
	}
	return out, nil
}

func normalizeSupervisors(items []string) ([]string, error) {
	if len(items) > 4 {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(items))
	for _, raw := range items {
		v := strings.ToLower(strings.TrimSpace(raw))
		switch v {
		case "doctoral", "博士生导师":
			v = "doctoral"
		case "master", "硕士生导师":
			v = "master"
		default:
			return nil, ErrInvalid
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, nil
}

func normalizeFieldOverride(sel HomepageFieldSelector, in HomepageFieldOverride) (HomepageFieldOverride, error) {
	switch sel.Field {
	case "photo":
		return HomepageFieldOverride{}, ErrInvalid
	case "supervisors":
		if in.Text != nil || in.Fields != nil || in.Sections != nil || in.Supervisors == nil {
			return HomepageFieldOverride{}, ErrInvalid
		}
		sup, err := normalizeSupervisors(*in.Supervisors)
		if err != nil {
			return HomepageFieldOverride{}, err
		}
		return HomepageFieldOverride{Supervisors: &sup}, nil
	case "fields":
		if sel.Label != "" {
			if in.Text == nil || in.Supervisors != nil || in.Fields != nil || in.Sections != nil {
				return HomepageFieldOverride{}, ErrInvalid
			}
			val := strings.TrimSpace(*in.Text)
			if val == "" || utf8.RuneCountInString(val) > 2048 {
				return HomepageFieldOverride{}, ErrInvalid
			}
			return HomepageFieldOverride{Text: &val}, nil
		}
		if in.Fields == nil || in.Text != nil || in.Supervisors != nil || in.Sections != nil {
			return HomepageFieldOverride{}, ErrInvalid
		}
		items := make([]appcore.TeacherHomepageField, 0, len(*in.Fields))
		for _, f := range *in.Fields {
			l, v := strings.TrimSpace(f.Label), strings.TrimSpace(f.Value)
			if l == "" || v == "" || utf8.RuneCountInString(l) > 160 || utf8.RuneCountInString(v) > 2048 {
				return HomepageFieldOverride{}, ErrInvalid
			}
			items = append(items, appcore.TeacherHomepageField{Label: l, Value: v})
		}
		return HomepageFieldOverride{Fields: &items}, nil
	case "sections":
		if sel.Label != "" {
			if in.Text == nil || in.Supervisors != nil || in.Fields != nil || in.Sections != nil {
				return HomepageFieldOverride{}, ErrInvalid
			}
			html := sanitizeHomepageHTML(*in.Text)
			if html == "" || utf8.RuneCountInString(html) > 32000 {
				return HomepageFieldOverride{}, ErrInvalid
			}
			return HomepageFieldOverride{Text: &html}, nil
		}
		if in.Sections == nil || in.Text != nil || in.Supervisors != nil || in.Fields != nil {
			return HomepageFieldOverride{}, ErrInvalid
		}
		items := make([]appcore.TeacherHomepageSection, 0, len(*in.Sections))
		for _, s := range *in.Sections {
			t, h := strings.TrimSpace(s.Title), sanitizeHomepageHTML(s.HTML)
			if t == "" || h == "" || utf8.RuneCountInString(t) > 160 || utf8.RuneCountInString(h) > 32000 {
				return HomepageFieldOverride{}, ErrInvalid
			}
			items = append(items, appcore.TeacherHomepageSection{Title: t, HTML: h})
		}
		return HomepageFieldOverride{Sections: &items}, nil
	case "biography", "research":
		if in.Text == nil || in.Supervisors != nil || in.Fields != nil || in.Sections != nil {
			return HomepageFieldOverride{}, ErrInvalid
		}
		html := sanitizeHomepageHTML(*in.Text)
		if html == "" || utf8.RuneCountInString(html) > 32000 {
			return HomepageFieldOverride{}, ErrInvalid
		}
		return HomepageFieldOverride{Text: &html}, nil
	default:
		if in.Text == nil || in.Supervisors != nil || in.Fields != nil || in.Sections != nil {
			return HomepageFieldOverride{}, ErrInvalid
		}
		val := strings.TrimSpace(*in.Text)
		if val == "" || utf8.RuneCountInString(val) > 512 {
			return HomepageFieldOverride{}, ErrInvalid
		}
		return HomepageFieldOverride{Text: &val}, nil
	}
}

type validatedImage struct {
	ContentType string
	Width       int32
	Height      int32
	SHA256      string
}

func validateScrapedImageBytes(data []byte, bodyImage bool) (validatedImage, error) {
	maxBytes := homepageMaxPortraitBytes
	maxDim := homepageMaxPortraitDim
	maxPixels := homepageMaxPortraitPixels
	if bodyImage {
		maxBytes = homepageMaxBodyImageBytes
		maxDim = homepageMaxBodyImageDim
		maxPixels = homepageMaxBodyImagePixels
	}
	if len(data) == 0 || len(data) > maxBytes {
		return validatedImage{}, ErrInvalid
	}
	detected := mimetype.Detect(data).String()
	switch detected {
	case "image/jpeg", "image/png":
	case "image/gif":
		if !bodyImage {
			return validatedImage{}, ErrInvalid
		}
	default:
		return validatedImage{}, ErrInvalid
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxDim || cfg.Height > maxDim || int64(cfg.Width)*int64(cfg.Height) > int64(maxPixels) {
		return validatedImage{}, ErrInvalid
	}
	sum := sha256.Sum256(data)
	return validatedImage{
		ContentType: detected,
		Width:       int32(cfg.Width),
		Height:      int32(cfg.Height),
		SHA256:      hex.EncodeToString(sum[:]),
	}, nil
}

// A transfer first commits an uploading row, so a crash or a rolled-back
// snapshot leaves an object the existing media reaper can find. Only the
// snapshot transaction may promote it to ready and create asset references.
type preparedHomepageImage struct {
	blobID string
	info   validatedImage
}

func (e *Extension) prepareHomepageImages(ctx context.Context, q *sqlc.Queries, in appcore.TeacherHomepageSnapshotInput, created *[]string, batch *bodyBatch) (map[*appcore.TeacherHomepageScrapedImage]preparedHomepageImage, error) {
	prepared := map[*appcore.TeacherHomepageScrapedImage]preparedHomepageImage{}
	byDigest := map[string]string{}
	prepare := func(img *appcore.TeacherHomepageScrapedImage, body bool) error {
		if img == nil || len(img.Data) == 0 {
			return nil
		}
		if e.Storage == nil {
			return errors.New("object storage not configured")
		}
		data := img.Data
		if body {
			clean, err := img.SanitizedBody()
			if err != nil {
				return ErrInvalid
			}
			data = clean.Data
		}
		info, err := validateScrapedImageBytes(data, body)
		if err != nil {
			return err
		}
		id := byDigest[info.SHA256]
		arg := sqlc.CreateMediaBlobParams{Driver: e.Storage.Kind(), Sha: info.SHA256, Size: int64(len(data)), ProtectionClass: objectstore.ProtectionStandard, StoredSize: int64(len(data)), Mime: info.ContentType}
		if body && !batch.pinned[info.SHA256] {
			id, err = batch.upload(ctx, e, arg, data, id, created)
			if err != nil {
				return err
			}
			if id == "" {
				return nil
			}
			byDigest[info.SHA256] = id
		} else if id == "" {
			row, err := q.CreateMediaBlob(ctx, arg)
			switch {
			case err == nil:
				id = row.ID
				*created = append(*created, id)
				if err := e.putHomepageImage(ctx, row.ObjectKey, data); err != nil {
					return err
				}
			case errors.Is(err, pgx.ErrNoRows):
				existing, err := q.LockMediaBlob(ctx, sqlc.LockMediaBlobParams{Driver: e.Storage.Kind(), ProtectionClass: objectstore.ProtectionStandard, Sha: info.SHA256})
				if err != nil {
					return err
				}
				if existing.State != "ready" {
					return ErrConflict
				}
				id = existing.ID
			default:
				return err
			}
			byDigest[info.SHA256] = id
		}
		prepared[img] = preparedHomepageImage{blobID: id, info: info}
		return nil
	}
	for _, p := range in.Result.Profiles {
		if err := prepare(p.Photo, false); err != nil {
			return nil, err
		}
		for _, media := range p.BodyMedia {
			if media.Kind == "image" {
				if err := prepare(media.Image, true); err != nil {
					return nil, err
				}
			}
		}
	}
	return prepared, nil
}

func (e *Extension) putHomepageImage(ctx context.Context, key string, data []byte) error {
	if err := os.MkdirAll(e.Storage.Staging(), 0700); err != nil {
		return err
	}
	tmp, err := objectstore.CreateStagingTemp(e.Storage.Staging(), "thp-*")
	if err != nil {
		return err
	}
	defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, 0); err != nil {
		return err
	}
	return e.Storage.Put(ctx, key, tmp)
}

func (img preparedHomepageImage) bind(ctx context.Context, q *sqlc.Queries, targetID, filename string) (string, error) {
	name := strings.TrimSpace(filename)
	if !attachment.ValidName(name) {
		ext := ".jpg"
		switch img.info.ContentType {
		case "image/png":
			ext = ".png"
		case "image/gif":
			ext = ".gif"
		}
		name = img.info.SHA256[:16] + ext
	}
	return q.CreateSystemMediaAsset(ctx, sqlc.CreateSystemMediaAssetParams{
		Blob: img.blobID, Purpose: "teacher_homepage_image", Filename: name, Mime: img.info.ContentType, Module: "teacher_homepage", TargetID: targetID,
	})
}

// validateAndBindUploadedPortrait verifies an uploaded teacher_homepage_image asset's dimensions and activates it.
func (e *Extension) validateAndBindUploadedPortrait(ctx context.Context, tx pgx.Tx, uid, schoolID, assetID, targetID string) (int32, int32, error) {
	if e.Storage == nil {
		return 0, 0, errors.New("object storage not configured")
	}
	q := sqlc.New(tx)
	row, err := q.LockTeacherHomepageImageUploadAsset(ctx, sqlc.LockTeacherHomepageImageUploadAssetParams{
		ID:  assetID,
		Uid: uid,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, ErrInvalid
	}
	if err != nil {
		return 0, 0, err
	}
	excluded, err := q.TeacherPhotoExcluded(ctx, sqlc.TeacherPhotoExcludedParams{Sid: schoolID, Asset: assetID})
	if err != nil {
		return 0, 0, err
	}
	if excluded {
		return 0, 0, ErrInvalid
	}
	if (row.MimeType != "image/jpeg" && row.MimeType != "image/png") || row.SizeBytes <= 0 || row.SizeBytes > homepageMaxPortraitBytes {
		return 0, 0, ErrInvalid
	}
	f, err := e.Storage.OpenBlob(ctx, tx, row.BlobID)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || (format != "jpeg" && format != "png") ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > homepageMaxPortraitDim || cfg.Height > homepageMaxPortraitDim ||
		int64(cfg.Width)*int64(cfg.Height) > homepageMaxPortraitPixels {
		return 0, 0, ErrInvalid
	}
	if err := q.ActivateTeacherHomepageImageAsset(ctx, sqlc.ActivateTeacherHomepageImageAssetParams{
		TargetID: targetID,
		ID:       assetID,
	}); err != nil {
		return 0, 0, err
	}
	return int32(cfg.Width), int32(cfg.Height), nil
}

// upsertTeacherHomepageSnapshot implements the SPI ingestion helper with domain allowlist,
// bluemonday HTML sanitization, image validation, and placeholder photo exclusion.
func (e *Extension) upsertTeacherHomepageSnapshot(ctx context.Context, a *appcore.API, in appcore.TeacherHomepageSnapshotInput) (appcore.TeacherHomepageSnapshotStats, error) {
	var stats appcore.TeacherHomepageSnapshotStats
	if in.SchoolID == "" || in.SiteID == "" {
		return stats, ErrInvalid
	}
	if _, err := a.Queries().GetTeacherHomepageSite(ctx, sqlc.GetTeacherHomepageSiteParams{SchoolID: in.SchoolID, ID: in.SiteID}); err != nil {
		return stats, err
	}
	var created []string
	batch := &bodyBatch{pool: a.Pool(), site: in.SiteID, id: rand.Text(), pinned: map[string]bool{}}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		for _, id := range created {
			// Only still-uploading blobs created by this invocation qualify.
			// Interrupted cleanup is retried by the stale-upload reaper.
			_ = a.Queries().AbandonMediaBlob(cleanup, id)
		}
		if len(batch.pinned) > 0 {
			_ = batch.release(cleanup)
		}
	}()
	prepared, err := e.prepareHomepageImages(ctx, a.Queries(), in, &created, batch)
	if err != nil {
		return stats, err
	}
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		slug, err := q.GetSchoolSlugByID(ctx, in.SchoolID)
		if err != nil {
			return err
		}
		if _, err := q.LockSchoolShare(ctx, slug); err != nil {
			return err
		}
		if _, err := q.GetTeacherHomepageSite(ctx, sqlc.GetTeacherHomepageSiteParams{
			SchoolID: in.SchoolID,
			ID:       in.SiteID,
		}); err != nil {
			return err
		}
		if _, err := q.LockHomepageSiteForSnapshot(ctx, in.SiteID); err != nil {
			return err
		}
		var allowedDomains, excludedPhotos []string
		al, aerr := q.GetTeacherHomepageAllowlist(ctx, in.SchoolID)
		if aerr == nil {
			allowedDomains = al.AllowedDomains
			excludedPhotos = al.ExcludedPhotoSha256s
		} else if !errors.Is(aerr, pgx.ErrNoRows) {
			return aerr
		}

		presentKeys := make([]string, 0, len(in.Result.Profiles))
		for _, prof := range in.Result.Profiles {
			sourceKey := strings.TrimSpace(prof.SourceKey)
			name := strings.TrimSpace(prof.Name)
			if sourceKey == "" || name == "" {
				return ErrInvalid
			}
			sourceURL, err := validateHTTPSURLForDomains(prof.SourceURL, allowedDomains, 1024)
			if err != nil {
				return fmt.Errorf("source_url rejected by allowlist: %w", ErrInvalid)
			}
			sup := []string{}
			if len(prof.Supervisors) > 0 {
				sup, err = normalizeSupervisors(prof.Supervisors)
				if err != nil {
					return err
				}
			}
			extraFields := make([]appcore.TeacherHomepageField, 0, len(prof.ExtraFields))
			for _, f := range prof.ExtraFields {
				l, v := strings.TrimSpace(f.Label), strings.TrimSpace(f.Value)
				if l != "" && v != "" {
					extraFields = append(extraFields, appcore.TeacherHomepageField{Label: l, Value: v})
				}
			}
			sections := make([]appcore.TeacherHomepageSection, 0, len(prof.Sections))
			for _, s := range prof.Sections {
				t, h := strings.TrimSpace(s.Title), sanitizeHomepageHTML(s.HTML)
				if t != "" && h != "" {
					sections = append(sections, appcore.TeacherHomepageSection{Title: t, HTML: h})
				}
			}
			extraJSON, err := json.Marshal(extraFields)
			if err != nil {
				return err
			}
			sectionsJSON, err := json.Marshal(sections)
			if err != nil {
				return err
			}
			candIDs := make([]string, 0, len(prof.CandidateTeacherIDs))
			for _, cid := range prof.CandidateTeacherIDs {
				cid = strings.TrimSpace(cid)
				if cid != "" && !slices.Contains(candIDs, cid) {
					candIDs = append(candIDs, cid)
				}
			}
			candCount := prof.CandidateCount
			if int(candCount) < len(candIDs) {
				candCount = int32(len(candIDs))
			}

			// First upsert profile metadata (without photo if we don't have profileID yet, or store photo after getting profileID).
			var photoAssetID string
			var photoWidth, photoHeight pgtype.Int4
			if prof.Photo != nil && len(prof.Photo.Data) > 0 {
				info := prepared[prof.Photo].info
				if slices.Contains(excludedPhotos, info.SHA256) {
					// Excluded placeholder portrait is silently dropped (and PG trigger also blocks any bypass).
					prof.Photo = nil
				}
			}

			profileID, err := q.UpsertTeacherHomepageProfile(ctx, sqlc.UpsertTeacherHomepageProfileParams{
				SchoolID:            in.SchoolID,
				SiteID:              in.SiteID,
				SourceKey:           sourceKey,
				SourceUrl:           sourceURL,
				Name:                name,
				Unit:                strings.TrimSpace(prof.Unit),
				Position:            strings.TrimSpace(prof.Position),
				Education:           strings.TrimSpace(prof.Education),
				Degree:              strings.TrimSpace(prof.Degree),
				Discipline:          strings.TrimSpace(prof.Discipline),
				Email:               strings.TrimSpace(prof.Email),
				Phone:               strings.TrimSpace(prof.Phone),
				OfficeLocation:      strings.TrimSpace(prof.OfficeLocation),
				HireDate:            strings.TrimSpace(prof.HireDate),
				BiographyHtml:       sanitizeHomepageHTML(prof.BiographyHTML),
				ResearchHtml:        sanitizeHomepageHTML(prof.ResearchHTML),
				Supervisors:         sup,
				ExtraFields:         extraJSON,
				Sections:            sectionsJSON,
				PhotoAssetID:        photoAssetID,
				PhotoWidth:          photoWidth,
				PhotoHeight:         photoHeight,
				AutoTeacherID:       strings.TrimSpace(prof.AutoTeacherID),
				MatchReason:         strings.TrimSpace(prof.MatchReason),
				CandidateTeacherIds: candIDs,
				CandidateCount:      candCount,
				SourceDigest:        strings.TrimSpace(prof.SourceDigest),
			})
			if err != nil {
				return err
			}

			if prof.Photo != nil && len(prof.Photo.Data) > 0 {
				img := prepared[prof.Photo]
				aid, err := img.bind(ctx, q, profileID, prof.Photo.Filename)
				if err != nil {
					return err
				}
				n, err := q.SetImportedHomepagePortrait(ctx, sqlc.SetImportedHomepagePortraitParams{SchoolID: in.SchoolID, ProfileID: profileID, AssetID: aid, Width: img.info.Width, Height: img.info.Height})
				if err != nil {
					return err
				}
				if n != 1 {
					return ErrConflict
				}
			}

			if err := q.DeleteTeacherHomepageBodyAssets(ctx, sqlc.DeleteTeacherHomepageBodyAssetsParams{
				SchoolID:  in.SchoolID,
				ProfileID: profileID,
			}); err != nil {
				return err
			}
			for idx, bm := range prof.BodyMedia {
				var mediaAssetID string
				var w, h pgtype.Int4
				if img, ok := prepared[bm.Image]; bm.Kind == "image" && ok && batch.pinned[img.info.SHA256] {
					info := img.info
					aid, serr := img.bind(ctx, q, profileID, bm.Image.Filename)
					if serr != nil {
						return serr
					}
					mediaAssetID = aid
					w = pgtype.Int4{Int32: info.Width, Valid: true}
					h = pgtype.Int4{Int32: info.Height, Valid: true}
				}
				if bm.Kind == "image" && mediaAssetID == "" {
					link, err := validateHTTPSURLForDomains(bm.LinkURL, allowedDomains, 2048)
					if err != nil {
						continue
					}
					bm.LinkURL = link
				}
				if _, err := q.InsertTeacherHomepageBodyAsset(ctx, sqlc.InsertTeacherHomepageBodyAssetParams{
					SchoolID:     in.SchoolID,
					ProfileID:    profileID,
					Kind:         bm.Kind,
					Field:        bm.Field,
					SectionTitle: strings.TrimSpace(bm.SectionTitle),
					Title:        strings.TrimSpace(bm.Title),
					LinkUrl:      strings.TrimSpace(bm.LinkURL),
					MediaAssetID: mediaAssetID,
					Width:        w,
					Height:       h,
					SortOrder:    int32(idx),
				}); err != nil {
					return err
				}
			}
			// Release any old unreferenced profile assets replaced during upsert.
			if err := attachment.Release(ctx, tx, "", "teacher_homepage", profileID); err != nil {
				return err
			}
			presentKeys = append(presentKeys, sourceKey)
		}

		if err := batch.publish(ctx, q, in.Result.Complete); err != nil {
			return err
		}
		if in.Result.Complete {
			if _, err := q.MarkAbsentSiteProfiles(ctx, sqlc.MarkAbsentSiteProfilesParams{
				SchoolID:    in.SchoolID,
				SiteID:      in.SiteID,
				PresentKeys: presentKeys,
			}); err != nil {
				return err
			}
			// Previously published bytes remain protected by generation 2 pins.
			absent, err := q.RemoveAbsentBodyReferences(ctx, in.SiteID)
			if err != nil {
				return err
			}
			for _, id := range absent {
				if err := attachment.Release(ctx, tx, "", "teacher_homepage", id); err != nil {
					return err
				}
			}
		}

		siteStats, err := q.ListMatchedSiteStats(ctx, sqlc.ListMatchedSiteStatsParams{
			SchoolID: in.SchoolID,
			SiteID:   in.SiteID,
		})
		if err != nil {
			return err
		}
		stats = appcore.TeacherHomepageSnapshotStats{
			SitesFetched:   1,
			MatchedCount:   siteStats.MatchedCount,
			UnmatchedCount: siteStats.UnmatchedCount,
		}
		return requestDirectory(ctx, a, tx, in.SchoolID)
	})
	return stats, err
}

// --- Rendering, Controls Application, and Contact Masking ---

type loadedAllowlist struct {
	AllowedDomains       []string
	AllowedFields        []HomepageFieldSelector
	FieldsCustomized     bool
	ExcludedPhotoSHA256s []string
	Revision             int32
	UpdatedAt            *time.Time
}

func loadSchoolAllowlist(ctx context.Context, q *sqlc.Queries, schoolID string) (loadedAllowlist, error) {
	row, err := q.GetTeacherHomepageAllowlist(ctx, schoolID)
	if errors.Is(err, pgx.ErrNoRows) {
		return loadedAllowlist{
			AllowedDomains:       []string{},
			AllowedFields:        defaultHomepageAllowedFields(),
			FieldsCustomized:     false,
			ExcludedPhotoSHA256s: []string{},
			Revision:             0,
		}, nil
	}
	if err != nil {
		return loadedAllowlist{}, err
	}
	fields := defaultHomepageAllowedFields()
	if row.FieldsCustomized {
		fields = []HomepageFieldSelector{}
		if len(row.AllowedFields) > 0 {
			if err := json.Unmarshal(row.AllowedFields, &fields); err != nil {
				return loadedAllowlist{}, err
			}
		}
	}
	u := row.UpdatedAt.Time
	domains := row.AllowedDomains
	if domains == nil {
		domains = []string{}
	}
	excluded := row.ExcludedPhotoSha256s
	if excluded == nil {
		excluded = []string{}
	}
	return loadedAllowlist{
		AllowedDomains:       domains,
		AllowedFields:        fields,
		FieldsCustomized:     row.FieldsCustomized,
		ExcludedPhotoSHA256s: excluded,
		Revision:             row.Revision,
		UpdatedAt:            &u,
	}, nil
}

type loadedControls struct {
	PageVisibility       string
	Independent          bool
	Rules                []HomepageFieldRule
	OverridePhotoAssetID string
	OverridePhotoWidth   int32
	OverridePhotoHeight  int32
	Revision             int32
	UpdatedAt            *time.Time
}

func loadTeacherControls(ctx context.Context, q *sqlc.Queries, schoolID, teacherID string) (loadedControls, error) {
	row, err := q.GetTeacherHomepageControls(ctx, sqlc.GetTeacherHomepageControlsParams{
		SchoolID:  schoolID,
		TeacherID: teacherID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return loadedControls{
			PageVisibility: "visible",
			Independent:    false,
			Rules:          []HomepageFieldRule{},
			Revision:       0,
		}, nil
	}
	if err != nil {
		return loadedControls{}, err
	}
	rules := []HomepageFieldRule{}
	if len(row.Rules) > 0 {
		if err := json.Unmarshal(row.Rules, &rules); err != nil {
			return loadedControls{}, err
		}
	}
	if row.OverridePhotoAssetID != "" {
		excluded, err := q.TeacherPhotoExcluded(ctx, sqlc.TeacherPhotoExcludedParams{Sid: schoolID, Asset: row.OverridePhotoAssetID})
		if err != nil {
			return loadedControls{}, err
		}
		if excluded {
			row.OverridePhotoAssetID = ""
			row.OverridePhotoWidth = pgtype.Int4{}
			row.OverridePhotoHeight = pgtype.Int4{}
		}
	}
	u := row.UpdatedAt.Time
	return loadedControls{
		PageVisibility:       row.PageVisibility,
		Independent:          row.Independent,
		Rules:                rules,
		OverridePhotoAssetID: row.OverridePhotoAssetID,
		OverridePhotoWidth:   row.OverridePhotoWidth.Int32,
		OverridePhotoHeight:  row.OverridePhotoHeight.Int32,
		Revision:             row.Revision,
		UpdatedAt:            &u,
	}, nil
}

type homepageRenderResult struct {
	Profile           *TeacherHomepageProfileView
	EffectivePhotoID  string
	AllowedBodyAssets map[string]sqlc.ListTeacherHomepageBodyAssetsRow
	ContactsAvailable bool
	DisplayRevision   int32
}

func renderTeacherHomepage(
	schoolSlug, teacherShortCode string,
	profile *sqlc.GetEffectiveTeacherHomepageProfileRow,
	bodyAssets []sqlc.ListTeacherHomepageBodyAssetsRow,
	controls loadedControls,
	allowlist loadedAllowlist,
	revealContacts bool,
) homepageRenderResult {
	res := homepageRenderResult{AllowedBodyAssets: map[string]sqlc.ListTeacherHomepageBodyAssetsRow{}}
	if controls.PageVisibility != "visible" {
		return res
	}
	if profile == nil && !controls.Independent {
		return res
	}

	allowed := make(map[HomepageFieldSelector]bool, len(allowlist.AllowedFields))
	for _, f := range allowlist.AllowedFields {
		allowed[HomepageFieldSelector{Field: f.Field, Label: normalizeHomepageLabelKey(f.Label)}] = true
	}
	rules := make(map[HomepageFieldSelector]HomepageFieldRule, len(controls.Rules))
	hiddenFields := map[string]bool{}
	for _, r := range controls.Rules {
		key := HomepageFieldSelector{Field: r.Field.Field, Label: normalizeHomepageLabelKey(r.Field.Label)}
		rules[key] = r
		if r.Hidden && key.Label == "" {
			hiddenFields[key.Field] = true
		}
	}

	// A mixed label can still contain a visible contact of the other type.
	hiddenFields["contact"] = hiddenFields["email"] && hiddenFields["phone"]

	out := &TeacherHomepageProfileView{
		Supervisors: []string{},
		ExtraFields: []appcore.TeacherHomepageField{},
		Sections:    []appcore.TeacherHomepageSection{},
		BodyMedia:   []HomepageBodyMediaItem{},
	}
	resolveScalar := func(field, sourceVal string) string {
		if hiddenFields[field] {
			return ""
		}
		key := HomepageFieldSelector{Field: field}
		if r, ok := rules[key]; ok {
			if r.Hidden {
				return ""
			}
			if r.Override != nil && r.Override.Text != nil {
				return *r.Override.Text
			}
		}
		if !allowed[key] {
			return ""
		}
		return sourceVal
	}

	var srcName, srcPos, srcEdu, srcDeg, srcDisc, srcBio, srcRes, srcEmail, srcPhone, srcOffice, srcHire string
	var srcSup []string
	var srcExtra []appcore.TeacherHomepageField
	var srcSections []appcore.TeacherHomepageSection
	if profile != nil {
		srcName, srcPos, srcEdu, srcDeg, srcDisc = profile.Name, profile.Position, profile.Education, profile.Degree, profile.Discipline
		srcBio, srcRes = profile.BiographyHtml, profile.ResearchHtml
		srcEmail, srcPhone, srcOffice, srcHire = profile.Email, profile.Phone, profile.OfficeLocation, profile.HireDate
		srcSup = profile.Supervisors
		if len(profile.ExtraFields) > 0 {
			_ = json.Unmarshal(profile.ExtraFields, &srcExtra)
		}
		if len(profile.Sections) > 0 {
			_ = json.Unmarshal(profile.Sections, &srcSections)
		}
	}

	out.Name = resolveScalar("name", srcName)
	out.Position = resolveScalar("position", srcPos)
	out.Education = resolveScalar("education", srcEdu)
	out.Degree = resolveScalar("degree", srcDeg)
	out.Discipline = resolveScalar("discipline", srcDisc)
	out.BiographyHTML = resolveScalar("biography", srcBio)
	out.ResearchHTML = resolveScalar("research", srcRes)
	out.Email = resolveScalar("email", srcEmail)
	out.Phone = resolveScalar("phone", srcPhone)
	out.OfficeLocation = resolveScalar("office_location", srcOffice)
	out.HireDate = resolveScalar("hire_date", srcHire)
	hasContacts := out.Email != "" || out.Phone != "" || out.OfficeLocation != ""
	var sourceDigest string
	if profile != nil {
		out.SourceURL = profile.SourceUrl
		out.Unit = profile.Unit
		ft := profile.FetchedAt.Time
		out.FetchedAt = &ft
		sourceDigest = profile.SourceDigest
	}

	// Supervisors
	if !hiddenFields["supervisors"] {
		key := HomepageFieldSelector{Field: "supervisors"}
		if r, ok := rules[key]; ok && r.Override != nil && r.Override.Supervisors != nil {
			out.Supervisors = slices.Clone(*r.Override.Supervisors)
		} else if allowed[key] && len(srcSup) > 0 {
			out.Supervisors = slices.Clone(srcSup)
		}
	}

	// Extra fields
	if !hiddenFields["fields"] {
		groupRule := rules[HomepageFieldSelector{Field: "fields"}]
		items := srcExtra
		groupOverridden := false
		if groupRule.Override != nil && groupRule.Override.Fields != nil {
			items = *groupRule.Override.Fields
			groupOverridden = true
		}
		seen := map[string]bool{}
		for _, f := range items {
			lk := normalizeHomepageLabelKey(f.Label)
			seen[lk] = true
			key := HomepageFieldSelector{Field: "fields", Label: lk}
			r := rules[key]
			if r.Hidden {
				continue
			}
			alias := homepageContactLabelAliases[lk]
			if alias != "" && hiddenFields[alias] {
				continue
			}
			val := f.Value
			overridden := groupOverridden
			if r.Override != nil && r.Override.Text != nil {
				val = *r.Override.Text
				overridden = true
			}
			if !overridden && !allowed[key] {
				continue
			}
			if val != "" {
				out.ExtraFields = append(out.ExtraFields, appcore.TeacherHomepageField{Label: f.Label, Value: val})
			}
		}
		for _, r := range controls.Rules {
			if r.Field.Field != "fields" || r.Field.Label == "" || r.Hidden || r.Override == nil || r.Override.Text == nil {
				continue
			}
			lk := normalizeHomepageLabelKey(r.Field.Label)
			if seen[lk] {
				continue
			}
			if alias := homepageContactLabelAliases[lk]; alias != "" && hiddenFields[alias] {
				continue
			}
			out.ExtraFields = append(out.ExtraFields, appcore.TeacherHomepageField{Label: r.Field.Label, Value: *r.Override.Text})
		}
	}

	// Sections
	visibleSections := map[string]bool{}
	if !hiddenFields["sections"] {
		groupRule := rules[HomepageFieldSelector{Field: "sections"}]
		items := srcSections
		groupOverridden := false
		if groupRule.Override != nil && groupRule.Override.Sections != nil {
			items = *groupRule.Override.Sections
			groupOverridden = true
		}
		seen := map[string]bool{}
		for _, s := range items {
			lk := normalizeHomepageLabelKey(s.Title)
			seen[lk] = true
			key := HomepageFieldSelector{Field: "sections", Label: lk}
			r := rules[key]
			if r.Hidden {
				continue
			}
			if alias := homepageContactLabelAliases[lk]; alias != "" && hiddenFields[alias] {
				continue
			}
			html := s.HTML
			overridden := groupOverridden
			if r.Override != nil && r.Override.Text != nil {
				html = *r.Override.Text
				overridden = true
			}
			if !overridden && !allowed[key] {
				continue
			}
			if html != "" {
				out.Sections = append(out.Sections, appcore.TeacherHomepageSection{Title: s.Title, HTML: html})
				visibleSections[lk] = true
			}
		}
		for _, r := range controls.Rules {
			if r.Field.Field != "sections" || r.Field.Label == "" || r.Hidden || r.Override == nil || r.Override.Text == nil {
				continue
			}
			lk := normalizeHomepageLabelKey(r.Field.Label)
			if seen[lk] {
				continue
			}
			if alias := homepageContactLabelAliases[lk]; alias != "" && hiddenFields[alias] {
				continue
			}
			out.Sections = append(out.Sections, appcore.TeacherHomepageSection{Title: r.Field.Label, HTML: *r.Override.Text})
			visibleSections[lk] = true
		}
	}

	// Effective Photo (override takes precedence over scraped photo; hidden suppresses both)
	if !hiddenFields["photo"] {
		photoURL := "/api/v1/schools/" + url.PathEscape(schoolSlug) + "/teachers/" + url.PathEscape(teacherShortCode) + "/homepage/photo"
		if controls.OverridePhotoAssetID != "" {
			res.EffectivePhotoID = controls.OverridePhotoAssetID
			out.Photo = &HomepagePhotoInfo{
				URL:    photoURL,
				Width:  controls.OverridePhotoWidth,
				Height: controls.OverridePhotoHeight,
			}
		} else if profile != nil && profile.PhotoAssetID != "" && allowed[HomepageFieldSelector{Field: "photo"}] {
			res.EffectivePhotoID = profile.PhotoAssetID
			out.Photo = &HomepagePhotoInfo{
				URL:    photoURL,
				Width:  profile.PhotoWidth.Int32,
				Height: profile.PhotoHeight.Int32,
			}
		}
	}

	// Body Media (filtered strictly by visible field/section)
	for _, ba := range bodyAssets {
		fieldVisible := false
		switch ba.Field {
		case "biography":
			fieldVisible = out.BiographyHTML != "" || (!hiddenFields["biography"] && allowed[HomepageFieldSelector{Field: "biography"}])
		case "research":
			fieldVisible = out.ResearchHTML != "" || (!hiddenFields["research"] && allowed[HomepageFieldSelector{Field: "research"}])
		case "sections":
			fieldVisible = visibleSections[normalizeHomepageLabelKey(ba.SectionTitle)]
		}
		if !fieldVisible {
			continue
		}
		item := HomepageBodyMediaItem{
			ID:           ba.ID,
			Kind:         ba.Kind,
			Field:        ba.Field,
			SectionTitle: ba.SectionTitle,
			Title:        maskContactsText(ba.Title, hiddenFields, revealContacts, &hasContacts),
			LinkURL:      maskContactLink(ba.LinkUrl, hiddenFields, revealContacts, &hasContacts),
		}
		if ba.Kind == "image" && ba.MediaAssetID != "" {
			item.AssetURL = "/api/v1/schools/" + url.PathEscape(schoolSlug) + "/teachers/" + url.PathEscape(teacherShortCode) + "/homepage/images/" + ba.MediaAssetID
			if ba.Width.Valid {
				w := ba.Width.Int32
				item.Width = &w
			}
			if ba.Height.Valid {
				h := ba.Height.Int32
				item.Height = &h
			}
			res.AllowedBodyAssets[ba.MediaAssetID] = ba
		}
		out.BodyMedia = append(out.BodyMedia, item)
	}

	out.BiographyHTML = maskContactsHTML(out.BiographyHTML, hiddenFields, revealContacts, &hasContacts)
	out.ResearchHTML = maskContactsHTML(out.ResearchHTML, hiddenFields, revealContacts, &hasContacts)
	contactLabel := func(label string, masked bool) bool {
		alias := homepageContactLabelAliases[normalizeHomepageLabelKey(label)]
		if alias == "" {
			return false
		}
		if !masked && (alias != "contact" || !hiddenFields["email"] && !hiddenFields["phone"]) {
			hasContacts = true
		}
		return true
	}
	for i := range out.ExtraFields {
		field := &out.ExtraFields[i]
		masked := maskContactsText(field.Value, hiddenFields, revealContacts, &hasContacts)
		if labelled := contactLabel(field.Label, masked != field.Value); !revealContacts && (labelled || masked != field.Value) {
			field.Value = homepageMaskedPlaceholder
		} else {
			field.Value = masked
		}
	}
	for i := range out.Sections {
		section := &out.Sections[i]
		original := section.HTML
		section.HTML = maskContactsHTML(original, hiddenFields, revealContacts, &hasContacts)
		if contactLabel(section.Title, section.HTML != original) && !revealContacts {
			section.HTML = homepageMaskedPlaceholder
		}
	}
	res.ContactsAvailable = hasContacts
	if !revealContacts {
		if out.Email != "" {
			out.Email = homepageMaskedPlaceholder
		}
		if out.Phone != "" {
			out.Phone = homepageMaskedPlaceholder
		}
		if out.OfficeLocation != "" {
			out.OfficeLocation = homepageMaskedPlaceholder
		}
	}

	hasContent := out.Name != "" || out.Position != "" || out.Education != "" || out.Degree != "" ||
		out.Discipline != "" || out.BiographyHTML != "" || out.ResearchHTML != "" ||
		out.Email != "" || out.Phone != "" || out.OfficeLocation != "" || out.HireDate != "" ||
		len(out.Supervisors) > 0 || len(out.ExtraFields) > 0 || len(out.Sections) > 0 ||
		out.Photo != nil || len(out.BodyMedia) > 0
	if !hasContent {
		return res
	}
	res.Profile = out
	res.DisplayRevision = homepageDisplayRevision(sourceDigest, controls.Revision, allowlist.Revision)
	return res
}

func validScheduleDays(days []int16) bool {
	if len(days) < 1 || len(days) > 28 {
		return false
	}
	seen := make(map[int16]bool, len(days))
	for _, d := range days {
		if d < 1 || d > 28 || seen[d] {
			return false
		}
		seen[d] = true
	}
	return true
}

func validSiteSchedule(days []int16, startMinute, windowMinutes int32, tz string) error {
	if !validScheduleDays(days) {
		return ErrInvalid
	}
	if startMinute < 0 || startMinute >= 1440 || windowMinutes < 5 || windowMinutes > 120 || startMinute+windowMinutes > 1440 {
		return ErrInvalid
	}
	tz = strings.TrimSpace(tz)
	if tz == "" || tz == "Local" || len(tz) > 64 {
		return ErrInvalid
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return ErrInvalid
	}
	return nil
}
