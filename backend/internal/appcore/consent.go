package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
)

// ErrConsentRequired signals that the authenticated user must accept current required legal documents.
var ErrConsentRequired = errors.New("consent required")

type RequiredConsent struct {
	DocumentKey   string `json:"document_key"`
	Version       string `json:"version"`
	Digest        string `json:"digest"`
	EffectiveDate string `json:"effective_date"`
	Title         string `json:"title"`
	Accepted      bool   `json:"accepted"`
}

type Terms struct {
	DocumentKey string            `json:"document_key"`
	Version     string            `json:"version"`
	Accepted    bool              `json:"accepted"`
	Documents   []RequiredConsent `json:"documents" nullable:"false"`
}

func extractConsentTitle(raw []byte, locale string) string {
	var trans map[string]struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(raw, &trans); err != nil {
		return ""
	}
	if entry, ok := trans[locale]; ok && entry.Title != "" {
		return entry.Title
	}
	if entry, ok := trans["zh-CN"]; ok && entry.Title != "" {
		return entry.Title
	}
	if entry, ok := trans["en-US"]; ok && entry.Title != "" {
		return entry.Title
	}
	return ""
}

// EffectiveLegalVersion is the immutable reference for a feature-specific agreement.
type EffectiveLegalVersion struct {
	Slug          string `json:"slug"`
	Version       string `json:"version"`
	Digest        string `json:"digest"`
	EffectiveDate string `json:"effective_date"`
	RereadVersion string `json:"reread_version,omitempty"`
}

// ResolveLegalVersion locks the publication slot for a caller's transaction.
// A missing agreement is an unavailable dependency, never an implicit waiver.
func ResolveLegalVersion(ctx context.Context, tx pgx.Tx, slug string) (EffectiveLegalVersion, error) {
	q := sqlc.New(tx)
	if err := q.ShareLegalDocument(ctx, slug); err != nil {
		return EffectiveLegalVersion{}, TransientError(ctx, "legal.lock", err)
	}
	v, err := ResolveLegalDocument(ctx, q, "", slug)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.Version == "") {
		return EffectiveLegalVersion{}, TransientError(ctx, "legal.effective", pgx.ErrNoRows)
	}
	if err != nil {
		return EffectiveLegalVersion{}, err
	}
	return EffectiveLegalVersion{Slug: v.Slug, Version: v.Version, Digest: v.Digest, EffectiveDate: v.EffectiveDate.Time.Format("2006-01-02"), RereadVersion: v.RereadVersion}, nil
}

// ResolveLegalDocument returns the same snapshot used by the consent and reading gates.
// An optional document without an effective version has an empty Version.
func ResolveLegalDocument(ctx context.Context, q *sqlc.Queries, uid, slug string) (sqlc.ResolveLegalVersionsRow, error) {
	if slug == "" {
		return sqlc.ResolveLegalVersionsRow{}, Invalid()
	}
	rows, err := q.ResolveLegalVersions(ctx, sqlc.ResolveLegalVersionsParams{Uid: uid, Slug: slug})
	if err != nil {
		return sqlc.ResolveLegalVersionsRow{}, err
	}
	if len(rows) == 0 {
		if slug == "terms" || slug == "privacy" {
			return sqlc.ResolveLegalVersionsRow{}, TransientError(ctx, "legal.effective", pgx.ErrNoRows)
		}
		return sqlc.ResolveLegalVersionsRow{}, pgx.ErrNoRows
	}
	doc := rows[0]
	if doc.RequiresConsent && doc.Version == "" {
		return doc, TransientError(ctx, "legal.effective", pgx.ErrNoRows)
	}
	return doc, nil
}

func requiredConsents(ctx context.Context, q *sqlc.Queries, uid string) ([]sqlc.ResolveLegalVersionsRow, error) {
	rows, err := q.ResolveLegalVersions(ctx, sqlc.ResolveLegalVersionsParams{Uid: uid})
	if err != nil {
		return nil, authReadError(ctx, "consent", err)
	}
	var terms, privacy bool
	for _, r := range rows {
		if r.Version == "" {
			return nil, TransientError(ctx, "legal.required", pgx.ErrNoRows)
		}
		terms = terms || r.Slug == "terms"
		privacy = privacy || r.Slug == "privacy"
	}
	if !terms || !privacy {
		return nil, TransientError(ctx, "legal.required", pgx.ErrNoRows)
	}
	return rows, nil
}

func (a *API) termsWithQueries(ctx context.Context, q *sqlc.Queries, uid string) (Terms, error) {
	rows, err := requiredConsents(ctx, q, uid)
	if err != nil {
		return Terms{}, err
	}
	locale := RequestLocale(ctx)
	if req := requestInfo(ctx).req; req != nil {
		locale = req.Header.Get("Accept-Language")
	}
	locale, _ = NegotiateLegalLocale("", locale)
	docs := make([]RequiredConsent, 0, len(rows))
	allAccepted := true
	primaryKey := "terms"
	primaryVer := ""
	for _, r := range rows {
		eff := ""
		if r.EffectiveDate.Valid {
			eff = r.EffectiveDate.Time.Format("2006-01-02")
		}
		docs = append(docs, RequiredConsent{
			DocumentKey:   r.Slug,
			Version:       r.Version,
			Digest:        r.Digest,
			EffectiveDate: eff,
			Title:         extractConsentTitle(r.Translations, locale),
			Accepted:      r.Accepted,
		})
		if !r.Accepted {
			allAccepted = false
		}
		if r.Slug == "terms" || primaryVer == "" {
			primaryKey = r.Slug
			primaryVer = r.Version
		}
	}
	return Terms{
		DocumentKey: primaryKey,
		Version:     primaryVer,
		Accepted:    allAccepted,
		Documents:   docs,
	}, nil
}

func (a *API) terms(ctx context.Context, uid string) (Terms, error) {
	return a.termsWithQueries(ctx, a.store.queries, uid)
}

func (a *API) checkTerms(ctx context.Context, uid string) error {
	status, err := a.store.queries.RequiredConsentStatus(ctx, uid)
	if err != nil {
		return authReadError(ctx, "consent", err)
	}
	if !status.Available {
		return TransientError(ctx, "legal.required", pgx.ErrNoRows)
	}
	if !status.Accepted {
		return ErrConsentRequired
	}
	return nil
}

func (a *API) consentProblem(ctx context.Context, p Principal) *Problem {
	err := a.checkTerms(ctx, p.ID)
	if err == nil {
		return nil
	}
	var problem *Problem
	if errors.As(err, &problem) {
		return problem
	}
	if errors.Is(err, ErrConsentRequired) {
		return NewError(403, "consent_required", "Consent required")
	}
	return authReadError(ctx, "consent", err)
}

type AcceptConsentItem struct {
	DocumentKey string `json:"document_key" minLength:"1" maxLength:"64"`
	Version     string `json:"version" minLength:"1" maxLength:"64"`
}

type acceptInput struct {
	Body struct {
		DocumentKey string              `json:"document_key,omitempty" maxLength:"64"`
		Version     string              `json:"version,omitempty" maxLength:"64"`
		Documents   []AcceptConsentItem `json:"documents,omitempty" maxItems:"16"`
		Source      string              `json:"source,omitempty" enum:"registration,version_update,feature"`
	}
}

type EligibilityItem struct {
	Action            string   `json:"action"`
	Allowed           bool     `json:"allowed"`
	MissingConditions []string `json:"missing_conditions" nullable:"false"`
}

type EligibilityBatch struct {
	School string            `json:"school"`
	Items  []EligibilityItem `json:"items" nullable:"false"`
}

func (a *API) consentRoutes() {
	member := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	const path = "/api/v1/auth/consents"
	Register(a, op("GET", path, "consents"), member, func(ctx context.Context, _ *struct{}) (*output[Terms], error) {
		terms, err := a.terms(ctx, Current(ctx).ID)
		return &output[Terms]{terms}, err
	})
	Register(a, op("POST", path, "acceptTerms"), member, func(ctx context.Context, in *acceptInput) (*output[Terms], error) {
		uid := Current(ctx).ID
		source := in.Body.Source
		if source == "" {
			source = "version_update"
		}
		var requested []AcceptConsentItem
		if len(in.Body.Documents) > 0 {
			requested = in.Body.Documents
		} else if strings.TrimSpace(in.Body.Version) != "" {
			key := strings.TrimSpace(in.Body.DocumentKey)
			if key == "" {
				key = "terms"
			}
			requested = []AcceptConsentItem{{DocumentKey: key, Version: strings.TrimSpace(in.Body.Version)}}
		} else {
			return nil, Invalid()
		}
		var result Terms
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := LockUserInTx(ctx, tx, uid, UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			if err := q.LockRequiredLegalDocuments(ctx); err != nil {
				return err
			}
			required, err := requiredConsents(ctx, q, uid)
			if err != nil {
				return err
			}
			bySlug := make(map[string]sqlc.ResolveLegalVersionsRow, len(required))
			for _, r := range required {
				bySlug[r.Slug] = r
			}
			for _, item := range requested {
				doc, ok := bySlug[item.DocumentKey]
				if !ok || doc.Version != item.Version {
					return Conflict()
				}
				if err := q.AcceptLegalConsent(ctx, sqlc.AcceptLegalConsentParams{
					Uid:         uid,
					DocumentKey: doc.Slug,
					Version:     doc.Version,
					Digest:      doc.Digest,
					Source:      source,
				}); err != nil {
					return err
				}
			}
			result, err = a.termsWithQueries(ctx, q, uid)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &output[Terms]{result}, nil
	})

	eligibilityPolicy := RoutePolicy{Auth: Member, Cache: CachePrivateETag, Guard: None, Consent: Required}
	Register(a, op("GET", "/api/v1/schools/{school}/eligibility", "checkSchoolEligibility"), eligibilityPolicy, func(ctx context.Context, in *struct {
		School  string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Actions string `query:"actions" required:"true" minLength:"1" maxLength:"512"`
	}) (*output[EligibilityBatch], error) {
		exists, err := a.Queries().ActiveSchoolExists(ctx, in.School)
		if err != nil {
			return nil, ResourceError(err)
		}
		if !exists {
			return nil, NotFound()
		}
		raw := strings.Split(in.Actions, ",")
		if len(raw) > 32 {
			return nil, Invalid()
		}
		p := Current(ctx)
		items := make([]EligibilityItem, 0, len(raw))
		seen := map[string]bool{}
		for _, act := range raw {
			act = strings.TrimSpace(act)
			if act == "" || len(act) > 64 || seen[act] {
				continue
			}
			seen[act] = true
			dec, err := a.EvaluateEligibility(ctx, EligibilityInput{
				Action:    act,
				School:    in.School,
				Principal: p,
				Operation: "checkSchoolEligibility",
			})
			if err != nil {
				return nil, TransientError(ctx, "eligibility", err)
			}
			missing := dec.MissingConditions
			if missing == nil {
				missing = []string{}
			}
			items = append(items, EligibilityItem{
				Action:            act,
				Allowed:           dec.Allowed,
				MissingConditions: missing,
			})
		}
		if len(items) == 0 {
			return nil, Invalid()
		}
		return &output[EligibilityBatch]{EligibilityBatch{School: in.School, Items: items}}, nil
	})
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
)

// NegotiateLegalLocale resolves an explicit query locale or Accept-Language header to one of the 8 user locales.
// Returns (resolvedLocale, fellBackToDefault).
func NegotiateLegalLocale(explicit, acceptLanguage string) (string, bool) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		if slices.Contains(localeByIndex, explicit) {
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
