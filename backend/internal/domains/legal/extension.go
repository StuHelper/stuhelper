package legal

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const managePermission = "legal.manage"

var (
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	varKeyPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

type Extension struct{}

func (*Extension) Capability() string { return "legal" }

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

func op(method, path, id string) app.Operation {
	return app.Operation{Method: method, Path: path, OperationID: id}
}

type PublicLegalDocument struct {
	Slug            string     `json:"slug"`
	Kind            string     `json:"kind" enum:"legal,help"`
	RequiresConsent bool       `json:"requires_consent"`
	RequiresReading bool       `json:"requires_reading"`
	Version         string     `json:"version"`
	Status          string     `json:"status" enum:"published,archived"`
	Locale          string     `json:"locale"`
	Fallback        bool       `json:"fallback"`
	Title           string     `json:"title"`
	HTML            string     `json:"html"`
	Digest          string     `json:"digest"`
	EffectiveDate   string     `json:"effective_date"`
	PublishedAt     *time.Time `json:"published_at,omitempty"`
}

type PublicLegalVersionSummary struct {
	Version       string     `json:"version"`
	Status        string     `json:"status" enum:"published,archived"`
	RequireReread bool       `json:"require_reread"`
	EffectiveDate string     `json:"effective_date"`
	Digest        string     `json:"digest"`
	PublishedAt   *time.Time `json:"published_at,omitempty"`
}

type ReadingStatus struct {
	Slug            string     `json:"slug"`
	RequiresReading bool       `json:"requires_reading"`
	Version         string     `json:"version,omitempty"`
	Digest          string     `json:"digest,omitempty"`
	RequireReread   bool       `json:"require_reread"`
	RereadVersion   string     `json:"reread_version,omitempty"`
	Confirmed       bool       `json:"confirmed"`
	MinReadSeconds  int        `json:"min_read_seconds"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	AvailableAt     *time.Time `json:"available_at,omitempty"`
	ConfirmedAt     *time.Time `json:"confirmed_at,omitempty"`
}

type AdminLegalDocument struct {
	Slug            string                    `json:"slug"`
	Kind            string                    `json:"kind" enum:"legal,help"`
	RequiresConsent bool                      `json:"requires_consent"`
	RequiresReading bool                      `json:"requires_reading"`
	Versions        []AdminLegalVersionHeader `json:"versions" nullable:"false"`
}

type AdminLegalVersionHeader struct {
	ChangedVariables []string   `json:"changed_variables,omitempty"`
	ID               string     `json:"id" format:"uuid"`
	Slug             string     `json:"slug"`
	Version          string     `json:"version"`
	Status           string     `json:"status" enum:"draft,published,archived"`
	RequireReread    bool       `json:"require_reread"`
	EffectiveDate    string     `json:"effective_date,omitempty"`
	Digest           string     `json:"publication_digest,omitempty"`
	PublishedAt      *time.Time `json:"published_at,omitempty"`
	Revision         int32      `json:"revision"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type AdminLegalVersionDetail struct {
	AdminLegalVersionHeader
	Translations     map[string]LocaleContent `json:"translations"`
	VariableSnapshot map[string]string        `json:"variable_snapshot,omitempty"`
	PublishedBy      string                   `json:"published_by,omitempty"`
}

type LegalPreviewResult struct {
	Slug              string                   `json:"slug"`
	Version           string                   `json:"version"`
	EffectiveDate     string                   `json:"effective_date,omitempty"`
	RequireReread     bool                     `json:"require_reread"`
	PublicationDigest string                   `json:"publication_digest"`
	VariableSnapshot  map[string]string        `json:"variable_snapshot"`
	Translations      map[string]LocaleContent `json:"translations"`
	Issues            []ValidationIssue        `json:"issues" nullable:"false"`
	ReadyToPublish    bool                     `json:"ready_to_publish"`
}

type LegalVariable struct {
	Key         string    `json:"key"`
	Description string    `json:"description"`
	Value       string    `json:"value"`
	Revision    int32     `json:"revision"`
	UpdatedBy   string    `json:"updated_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func formatDate(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

func parseDate(s string) (pgtype.Date, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return pgtype.Date{}, app.Invalid()
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func decodeTranslations(raw []byte) (map[string]LocaleContent, error) {
	out := map[string]LocaleContent{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func toPublicDoc(doc sqlc.PlatformLegalDocument, v sqlc.GetPublicLegalVersionRow, reqLocale string, negotiatedFallback bool) (PublicLegalDocument, error) {
	trans, err := decodeTranslations(v.Translations)
	if err != nil {
		return PublicLegalDocument{}, err
	}
	chosen := reqLocale
	fallback := negotiatedFallback
	entry, ok := trans[chosen]
	if !ok || strings.TrimSpace(entry.HTML) == "" {
		chosen = "zh-CN"
		fallback = true
		entry = trans[chosen]
	}
	res := PublicLegalDocument{
		Slug:            doc.Slug,
		Kind:            doc.Kind,
		RequiresConsent: doc.RequiresConsent,
		RequiresReading: doc.RequiresReading,
		Version:         v.Version,
		Status:          v.Status,
		Locale:          chosen,
		Fallback:        fallback,
		Title:           entry.Title,
		HTML:            entry.HTML,
		Digest:          v.PublicationDigest,
		EffectiveDate:   formatDate(v.EffectiveDate),
	}
	if v.PublishedAt.Valid {
		t := v.PublishedAt.Time
		res.PublishedAt = &t
	}
	return res, nil
}

func toAdminDetail(
	id, slug, version, status string,
	requireReread bool,
	effectiveDate pgtype.Date,
	translations, variableSnapshot []byte,
	publicationDigest string,
	publishedAt pgtype.Timestamptz,
	publishedBy string,
	revision int32,
	createdAt, updatedAt pgtype.Timestamptz,
) (AdminLegalVersionDetail, error) {
	trans, err := decodeTranslations(translations)
	if err != nil {
		return AdminLegalVersionDetail{}, err
	}
	var snap map[string]string
	if len(variableSnapshot) > 0 {
		_ = json.Unmarshal(variableSnapshot, &snap)
	}
	d := AdminLegalVersionDetail{
		AdminLegalVersionHeader: AdminLegalVersionHeader{
			ID:            id,
			Slug:          slug,
			Version:       version,
			Status:        status,
			RequireReread: requireReread,
			EffectiveDate: formatDate(effectiveDate),
			Digest:        publicationDigest,
			Revision:      revision,
			CreatedAt:     createdAt.Time,
			UpdatedAt:     updatedAt.Time,
		},
		Translations:     trans,
		VariableSnapshot: snap,
		PublishedBy:      publishedBy,
	}
	if publishedAt.Valid {
		t := publishedAt.Time
		d.PublishedAt = &t
	}
	return d, nil
}

func changedVariables(snapshot, live map[string]string) []string {
	var changed []string
	for key, value := range snapshot {
		if v, ok := live[key]; !ok || v != value {
			changed = append(changed, key)
		}
	}
	slices.Sort(changed)
	return changed
}

func loadDBVars(ctx context.Context, q *sqlc.Queries) (map[string]string, error) {
	rows, err := q.ListLegalVariables(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Value
	}
	return out, nil
}

func (e *Extension) Register(a *app.API) {
	public := app.RoutePolicy{Auth: app.Public, Cache: app.CachePublicETag, Guard: app.None, Consent: app.Exempt}
	memberRead := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Exempt}
	memberWrite := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Exempt}
	adminPolicy := app.AdminPolicy(managePermission, app.ScopeGlobal)

	// --- Public Legal Routes ---
	registerCurrentDocuments(a)

	app.Register(a, op("GET", "/api/v1/legal/documents/{slug}/versions", "listPublicLegalVersions"), public, func(ctx context.Context, in *struct {
		Slug string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
	}) (*out[[]PublicLegalVersionSummary], error) {
		if _, err := a.Queries().GetLegalDocument(ctx, in.Slug); err != nil {
			return nil, app.ResourceError(err)
		}
		rows, err := a.Queries().ListPublishedLegalHistory(ctx, in.Slug)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		items := make([]PublicLegalVersionSummary, 0, len(rows))
		for _, r := range rows {
			item := PublicLegalVersionSummary{
				Version:       r.Version,
				Status:        r.Status,
				RequireReread: r.RequireReread,
				EffectiveDate: formatDate(r.EffectiveDate),
				Digest:        r.PublicationDigest,
			}
			if r.PublishedAt.Valid {
				t := r.PublishedAt.Time
				item.PublishedAt = &t
			}
			items = append(items, item)
		}
		return reply(items, nil)
	})

	app.Register(a, op("GET", "/api/v1/legal/documents/{slug}/versions/{version}", "getPublicLegalVersion"), public, func(ctx context.Context, in *struct {
		Slug           string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version        string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
		Locale         string `query:"locale" maxLength:"16"`
		AcceptLanguage string `header:"Accept-Language"`
	}) (*out[PublicLegalDocument], error) {
		doc, err := a.Queries().GetLegalDocument(ctx, in.Slug)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		v, err := a.Queries().GetPublicLegalVersion(ctx, sqlc.GetPublicLegalVersionParams{Slug: in.Slug, Version: in.Version})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		loc, fb := NegotiateLocale(in.Locale, in.AcceptLanguage)
		res, err := toPublicDoc(doc, v, loc, fb)
		return reply(res, err)
	})

	// --- Mandatory Reading Gate Routes ---
	minimum := func(ctx context.Context, slug string) (time.Duration, int, error) {
		duration := a.Config().MinReadDuration()
		if slug == "review-faq" {
			policies, err := a.Store().Snapshot(ctx, "", app.ReviewFAQSeconds)
			if err != nil {
				return 0, 0, err
			}
			if policies[0].Revision > 0 {
				seconds, _ := app.PolicyValue(policies, app.ReviewFAQSeconds)
				duration = time.Duration(seconds) * time.Second
			}
		}
		return duration, int(duration / time.Second), nil
	}

	app.Register(a, op("GET", "/api/v1/legal/reading/{slug}", "getLegalReadingStatus"), memberRead, func(ctx context.Context, in *struct {
		Slug           string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Locale         string `query:"locale" maxLength:"16"`
		AcceptLanguage string `header:"Accept-Language"`
	}) (*out[ReadingStatus], error) {
		minRead, minReadSec, readErr := minimum(ctx, in.Slug)
		if readErr != nil {
			return nil, readErr
		}
		uid := app.Current(ctx).ID
		doc, err := app.ResolveLegalDocument(ctx, a.Queries(), uid, in.Slug)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		st := ReadingStatus{
			Slug: doc.Slug, RequiresReading: doc.RequiresReading, Version: doc.Version, Digest: doc.Digest,
			RequireReread: doc.RereadVersion != "", RereadVersion: doc.RereadVersion, MinReadSeconds: minReadSec,
			Confirmed: doc.Version == "" || doc.Confirmed,
		}
		if doc.Version == "" {
			return reply(st, nil)
		}
		loc, _ := NegotiateLocale(in.Locale, in.AcceptLanguage)
		if attempt, aerr := a.Queries().GetReadingAttempt(ctx, sqlc.GetReadingAttemptParams{Uid: uid, Slug: in.Slug, Locale: loc}); aerr == nil {
			if attempt.Version == doc.Version && attempt.Digest == doc.Digest {
				started := attempt.StartedAt.Time
				avail := started.Add(minRead)
				st.StartedAt = &started
				st.AvailableAt = &avail
			}
		} else if !errors.Is(aerr, pgx.ErrNoRows) {
			return nil, app.ResourceError(aerr)
		}
		return reply(st, nil)
	})

	app.Register(a, op("POST", "/api/v1/legal/reading/{slug}/start", "startLegalReading"), memberWrite, func(ctx context.Context, in *struct {
		Slug           string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		AcceptLanguage string `header:"Accept-Language"`
		Body           *struct {
			Locale string `json:"locale,omitempty" maxLength:"16"`
		}
	}) (*out[ReadingStatus], error) {
		minRead, minReadSec, readErr := minimum(ctx, in.Slug)
		if readErr != nil {
			return nil, readErr
		}
		uid := app.Current(ctx).ID
		explicitLoc := ""
		if in.Body != nil {
			explicitLoc = in.Body.Locale
		}
		loc, _ := NegotiateLocale(explicitLoc, in.AcceptLanguage)
		var st ReadingStatus
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			if err := q.ShareLegalDocument(ctx, in.Slug); err != nil {
				return err
			}
			doc, err := app.ResolveLegalDocument(ctx, q, uid, in.Slug)
			if err != nil {
				return err
			}
			if doc.Version == "" {
				return app.NotFound()
			}
			attempt, err := q.UpsertReadingAttempt(ctx, sqlc.UpsertReadingAttemptParams{
				Uid:     uid,
				Slug:    in.Slug,
				Locale:  loc,
				Version: doc.Version,
				Digest:  doc.Digest,
			})
			if err != nil {
				return err
			}
			started := attempt.StartedAt.Time
			avail := started.Add(minRead)
			st = ReadingStatus{
				Slug:            doc.Slug,
				RequiresReading: doc.RequiresReading,
				Version:         doc.Version,
				Digest:          doc.Digest,
				RequireReread:   doc.RereadVersion != "",
				RereadVersion:   doc.RereadVersion,
				MinReadSeconds:  minReadSec,
				Confirmed:       doc.Confirmed,
				StartedAt:       &started,
				AvailableAt:     &avail,
			}
			return nil
		})
		return reply(st, err)
	})

	app.Register(a, op("PUT", "/api/v1/legal/reading/{slug}/confirm", "confirmLegalReading"), memberWrite, func(ctx context.Context, in *struct {
		Slug           string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		AcceptLanguage string `header:"Accept-Language"`
		Body           struct {
			Version       string `json:"version" minLength:"1" maxLength:"64"`
			Digest        string `json:"digest" pattern:"^[0-9a-f]{64}$"`
			Locale        string `json:"locale,omitempty" maxLength:"16"`
			ScrolledToEnd bool   `json:"scrolled_to_end"`
		}
	}) (*out[ReadingStatus], error) {
		minRead, minReadSec, readErr := minimum(ctx, in.Slug)
		if readErr != nil {
			return nil, readErr
		}
		if !in.Body.ScrolledToEnd {
			return nil, app.Invalid()
		}
		uid := app.Current(ctx).ID
		loc, _ := NegotiateLocale(in.Body.Locale, in.AcceptLanguage)
		var st ReadingStatus
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			if err := q.ShareLegalDocument(ctx, in.Slug); err != nil {
				return err
			}
			doc, err := app.ResolveLegalDocument(ctx, q, uid, in.Slug)
			if err != nil {
				return err
			}
			if doc.Version == "" {
				return app.NotFound()
			}
			if doc.Version != in.Body.Version || doc.Digest != in.Body.Digest {
				return app.Conflict()
			}
			attempt, err := q.GetReadingAttempt(ctx, sqlc.GetReadingAttemptParams{Uid: uid, Slug: in.Slug, Locale: loc})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NewError(422, "invalid", "Reading timer has not started")
			}
			if err != nil {
				return err
			}
			if attempt.Version != doc.Version || attempt.Digest != doc.Digest {
				return app.Conflict()
			}
			avail := attempt.StartedAt.Time.Add(minRead)
			if attempt.CheckedAt.Time.Before(avail) {
				return app.NewError(422, "invalid", "Minimum reading duration not yet elapsed")
			}
			confirmedAt, err := q.ConfirmReading(ctx, sqlc.ConfirmReadingParams{
				Uid:     uid,
				Slug:    in.Slug,
				Version: doc.Version,
				Locale:  loc,
				Digest:  doc.Digest,
			})
			if err != nil {
				return err
			}
			started := attempt.StartedAt.Time
			cAt := confirmedAt.Time
			st = ReadingStatus{
				Slug:            doc.Slug,
				RequiresReading: doc.RequiresReading,
				Version:         doc.Version,
				Digest:          doc.Digest,
				RequireReread:   doc.RereadVersion != "",
				RereadVersion:   doc.RereadVersion,
				Confirmed:       true,
				MinReadSeconds:  minReadSec,
				StartedAt:       &started,
				AvailableAt:     &avail,
				ConfirmedAt:     &cAt,
			}
			return nil
		})
		return reply(st, err)
	})

	// --- Admin Legal CMS Routes ---
	const adminBase = "/api/v1/admin/legal"

	app.Register(a, op("GET", adminBase+"/documents", "listAdminLegalDocuments"), adminPolicy, func(ctx context.Context, _ *struct{}) (*out[[]AdminLegalDocument], error) {
		docs, err := a.Queries().ListLegalDocuments(ctx)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		versions, err := a.Queries().AdminListLegalVersions(ctx, "")
		if err != nil {
			return nil, app.ResourceError(err)
		}
		live, err := loadDBVars(ctx, a.Queries())
		if err != nil {
			return nil, err
		}
		bySlug := make(map[string][]AdminLegalVersionHeader, len(docs))
		for _, v := range versions {
			var snapshot map[string]string
			if len(v.VariableSnapshot) > 0 {
				if err := json.Unmarshal(v.VariableSnapshot, &snapshot); err != nil {
					return nil, err
				}
			}
			h := AdminLegalVersionHeader{
				ChangedVariables: changedVariables(snapshot, live),
				ID:               v.ID,
				Slug:             v.Slug,
				Version:          v.Version,
				Status:           v.Status,
				RequireReread:    v.RequireReread,
				EffectiveDate:    formatDate(v.EffectiveDate),
				Digest:           v.PublicationDigest,
				Revision:         v.Revision,
				CreatedAt:        v.CreatedAt.Time,
				UpdatedAt:        v.UpdatedAt.Time,
			}
			if v.PublishedAt.Valid {
				t := v.PublishedAt.Time
				h.PublishedAt = &t
			}
			bySlug[v.Slug] = append(bySlug[v.Slug], h)
		}
		outDocs := make([]AdminLegalDocument, 0, len(docs))
		for _, d := range docs {
			vs := bySlug[d.Slug]
			if vs == nil {
				vs = []AdminLegalVersionHeader{}
			}
			outDocs = append(outDocs, AdminLegalDocument{
				Slug:            d.Slug,
				Kind:            d.Kind,
				RequiresConsent: d.RequiresConsent,
				RequiresReading: d.RequiresReading,
				Versions:        vs,
			})
		}
		return reply(outDocs, nil)
	})

	app.Register(a, op("POST", adminBase+"/documents/{slug}/versions", "createAdminLegalDraft"), adminPolicy, func(ctx context.Context, in *struct {
		Slug string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Version       string                   `json:"version" minLength:"1" maxLength:"64"`
			RequireReread bool                     `json:"require_reread,omitempty"`
			EffectiveDate string                   `json:"effective_date,omitempty" maxLength:"10"`
			Translations  map[string]LocaleContent `json:"translations,omitempty"`
			app.ReasonInput
		}
	}) (*out[AdminLegalVersionDetail], error) {
		if !versionPattern.MatchString(in.Body.Version) {
			return nil, app.Invalid()
		}
		effDate, err := parseDate(in.Body.EffectiveDate)
		if err != nil {
			return nil, err
		}
		reason := strings.TrimSpace(in.Body.Reason)
		if reason == "" && !app.Current(ctx).IsSuperAdmin {
			return nil, app.Invalid()
		}
		trans := map[string]LocaleContent{}
		for loc, c := range in.Body.Translations {
			if !slices.Contains(SupportedLocales, loc) {
				return nil, app.Invalid()
			}
			trans[loc] = LocaleContent{Title: strings.TrimSpace(c.Title), Markdown: c.Markdown}
		}
		transJSON, err := json.Marshal(trans)
		if err != nil {
			return nil, err
		}
		uid := app.Current(ctx).ID
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "legal.draft.create:" + in.Slug + ":" + uid,
			Key:     in.Key,
			Request: in,
			Authorize: func(tx pgx.Tx) error {
				_, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, reason)
				return err
			},
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (AdminLegalVersionDetail, error) {
			q := sqlc.New(tx)
			if _, err := q.GetLegalDocument(ctx, in.Slug); err != nil {
				return AdminLegalVersionDetail{}, err
			}
			row, err := q.CreateLegalDraft(ctx, sqlc.CreateLegalDraftParams{
				Slug:          in.Slug,
				Version:       in.Body.Version,
				RequireReread: in.Body.RequireReread,
				EffectiveDate: effDate,
				Translations:  transJSON,
			})
			if err != nil {
				return AdminLegalVersionDetail{}, err
			}
			if err := app.InsertAudit(ctx, tx, uid, app.AuditEvent{
				Action: "legal.version.create_draft",
				Kind:   "legal_document_version",
				Target: in.Slug + ":" + in.Body.Version,
				Scope:  app.GlobalScope,
				Reason: reason,
				After:  map[string]any{"slug": in.Slug, "version": in.Body.Version},
			}); err != nil {
				return AdminLegalVersionDetail{}, err
			}
			return toAdminDetail(row.ID, row.Slug, row.Version, row.Status, row.RequireReread, row.EffectiveDate, row.Translations, row.VariableSnapshot, row.PublicationDigest, row.PublishedAt, row.PublishedBy, row.Revision, row.CreatedAt, row.UpdatedAt)
		}))
	})

	app.Register(a, op("GET", adminBase+"/documents/{slug}/versions/{version}", "getAdminLegalVersion"), adminPolicy, func(ctx context.Context, in *struct {
		Slug    string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
	}) (*out[AdminLegalVersionDetail], error) {
		row, err := a.Queries().AdminGetLegalVersion(ctx, sqlc.AdminGetLegalVersionParams{Slug: in.Slug, Version: in.Version})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		d, err := toAdminDetail(row.ID, row.Slug, row.Version, row.Status, row.RequireReread, row.EffectiveDate, row.Translations, row.VariableSnapshot, row.PublicationDigest, row.PublishedAt, row.PublishedBy, row.Revision, row.CreatedAt, row.UpdatedAt)
		if err != nil {
			return nil, err
		}
		live, err := loadDBVars(ctx, a.Queries())
		d.ChangedVariables = changedVariables(d.VariableSnapshot, live)
		return reply(d, err)
	})

	app.Register(a, op("PUT", adminBase+"/documents/{slug}/versions/{version}", "updateAdminLegalDraft"), adminPolicy, func(ctx context.Context, in *struct {
		Slug    string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
		Body    struct {
			app.ExpectedRevision
			app.ReasonInput
			RequireReread *bool                    `json:"require_reread,omitempty"`
			EffectiveDate *string                  `json:"effective_date,omitempty" maxLength:"10"`
			Translations  map[string]LocaleContent `json:"translations,omitempty"`
		}
	}) (*out[AdminLegalVersionDetail], error) {
		var effDate pgtype.Date
		setEff := false
		if in.Body.EffectiveDate != nil {
			var err error
			effDate, err = parseDate(*in.Body.EffectiveDate)
			if err != nil {
				return nil, err
			}
			setEff = true
		}
		for loc := range in.Body.Translations {
			if !slices.Contains(SupportedLocales, loc) {
				return nil, app.Invalid()
			}
		}
		var detail AdminLegalVersionDetail
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			locked, err := q.LockLegalDocumentVersion(ctx, sqlc.LockLegalDocumentVersionParams{Slug: in.Slug, Version: in.Version})
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Reason); err != nil {
				return app.AuditEvent{}, err
			}
			if locked.Status != "draft" || locked.Revision != in.Body.Expected {
				return app.AuditEvent{}, app.Conflict()
			}
			merged, err := decodeTranslations(locked.Translations)
			if err != nil {
				return app.AuditEvent{}, err
			}
			for loc, c := range in.Body.Translations {
				merged[loc] = LocaleContent{Title: strings.TrimSpace(c.Title), Markdown: c.Markdown}
			}
			transJSON, err := json.Marshal(merged)
			if err != nil {
				return app.AuditEvent{}, err
			}
			var rr pgtype.Bool
			if in.Body.RequireReread != nil {
				rr = pgtype.Bool{Bool: *in.Body.RequireReread, Valid: true}
			}
			row, err := q.UpdateLegalDraft(ctx, sqlc.UpdateLegalDraftParams{
				Slug:             in.Slug,
				Version:          in.Version,
				Expected:         in.Body.Expected,
				RequireReread:    rr,
				SetEffectiveDate: setEff,
				EffectiveDate:    effDate,
				Translations:     transJSON,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.AuditEvent{}, app.Conflict()
			}
			if err != nil {
				return app.AuditEvent{}, err
			}
			detail, err = toAdminDetail(row.ID, row.Slug, row.Version, row.Status, row.RequireReread, row.EffectiveDate, row.Translations, row.VariableSnapshot, row.PublicationDigest, row.PublishedAt, row.PublishedBy, row.Revision, row.CreatedAt, row.UpdatedAt)
			return app.AuditEvent{
				Action: "legal.version.update_draft",
				Kind:   "legal_document_version",
				Target: in.Slug + ":" + in.Version,
				Scope:  app.GlobalScope,
				After:  map[string]any{"revision": row.Revision},
			}, err
		})
		return reply(detail, err)
	})

	app.Register(a, op("DELETE", adminBase+"/documents/{slug}/versions/{version}", "deleteAdminLegalDraft"), adminPolicy, func(ctx context.Context, in *struct {
		Slug    string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
		Body    *app.ReasonInput
	}) (*struct{}, error) {
		err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			locked, err := q.LockLegalDocumentVersion(ctx, sqlc.LockLegalDocumentVersionParams{Slug: in.Slug, Version: in.Version})
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Value()); err != nil {
				return app.AuditEvent{}, err
			}
			if locked.Status != "draft" {
				return app.AuditEvent{}, app.Conflict()
			}
			n, err := q.DeleteLegalDraft(ctx, sqlc.DeleteLegalDraftParams{Slug: in.Slug, Version: in.Version})
			if err != nil {
				return app.AuditEvent{}, err
			}
			if n != 1 {
				return app.AuditEvent{}, app.Conflict()
			}
			return app.AuditEvent{
				Action: "legal.version.delete_draft",
				Kind:   "legal_document_version",
				Target: in.Slug + ":" + in.Version,
				Scope:  app.GlobalScope,
				After:  map[string]any{"deleted": true},
			}, nil
		})
		return &struct{}{}, err
	})

	app.Register(a, op("POST", adminBase+"/documents/{slug}/versions/{version}/preview", "previewAdminLegalVersion"), adminPolicy, func(ctx context.Context, in *struct {
		Slug    string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
		Body    *struct {
			EffectiveDate string `json:"effective_date,omitempty" maxLength:"10"`
		}
	}) (*out[LegalPreviewResult], error) {
		row, err := a.Queries().AdminGetLegalVersion(ctx, sqlc.AdminGetLegalVersionParams{Slug: in.Slug, Version: in.Version})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		eff := formatDate(row.EffectiveDate)
		if in.Body != nil && strings.TrimSpace(in.Body.EffectiveDate) != "" {
			if _, err := parseDate(in.Body.EffectiveDate); err != nil {
				return nil, err
			}
			eff = strings.TrimSpace(in.Body.EffectiveDate)
		}
		draft, err := decodeTranslations(row.Translations)
		if err != nil {
			return nil, err
		}
		vars, err := loadDBVars(ctx, a.Queries())
		if err != nil {
			return nil, err
		}
		rendered, snap, digest, issues, err := ValidateAndRenderAll(row.Slug, row.Version, eff, row.RequireReread, draft, vars)
		if err != nil {
			return nil, err
		}
		return reply(LegalPreviewResult{
			Slug:              row.Slug,
			Version:           row.Version,
			EffectiveDate:     eff,
			RequireReread:     row.RequireReread,
			PublicationDigest: digest,
			VariableSnapshot:  snap,
			Translations:      rendered,
			Issues:            issues,
			ReadyToPublish:    len(issues) == 0 && row.Status == "draft",
		}, nil)
	})

	app.Register(a, op("POST", adminBase+"/documents/{slug}/versions/{version}/publish", "publishAdminLegalVersion"), adminPolicy, func(ctx context.Context, in *struct {
		Slug    string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
		Body    struct {
			app.ExpectedRevision
			app.ReasonInput
			EffectiveDate     string `json:"effective_date,omitempty" maxLength:"10"`
			PublicationDigest string `json:"publication_digest" pattern:"^[0-9a-f]{64}$"`
		}
	}) (*out[AdminLegalVersionDetail], error) {
		var detail AdminLegalVersionDetail
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			if _, err := q.LockLegalDocument(ctx, in.Slug); err != nil {
				return app.AuditEvent{}, err
			}
			locked, err := q.LockLegalDocumentVersion(ctx, sqlc.LockLegalDocumentVersionParams{Slug: in.Slug, Version: in.Version})
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Reason); err != nil {
				return app.AuditEvent{}, err
			}
			if locked.Status != "draft" || locked.Revision != in.Body.Expected {
				return app.AuditEvent{}, app.Conflict()
			}
			effStr := formatDate(locked.EffectiveDate)
			effDate := locked.EffectiveDate
			if strings.TrimSpace(in.Body.EffectiveDate) != "" {
				parsed, perr := parseDate(in.Body.EffectiveDate)
				if perr != nil {
					return app.AuditEvent{}, perr
				}
				effDate = parsed
				effStr = formatDate(parsed)
			}
			if !effDate.Valid {
				return app.AuditEvent{}, app.Invalid()
			}
			draft, err := decodeTranslations(locked.Translations)
			if err != nil {
				return app.AuditEvent{}, err
			}
			vars, err := loadDBVars(ctx, q)
			if err != nil {
				return app.AuditEvent{}, err
			}
			rendered, snap, digest, issues, err := ValidateAndRenderAll(locked.Slug, locked.Version, effStr, locked.RequireReread, draft, vars)
			if err != nil {
				return app.AuditEvent{}, err
			}
			if len(issues) > 0 {
				return app.AuditEvent{}, app.NewError(422, "invalid", issues[0].Message)
			}
			if digest != in.Body.PublicationDigest {
				return app.AuditEvent{}, app.Conflict()
			}
			transJSON, err := json.Marshal(rendered)
			if err != nil {
				return app.AuditEvent{}, err
			}
			snapJSON, err := json.Marshal(snap)
			if err != nil {
				return app.AuditEvent{}, err
			}
			row, err := q.PublishLegalVersion(ctx, sqlc.PublishLegalVersionParams{
				Slug:              in.Slug,
				Version:           in.Version,
				Expected:          in.Body.Expected,
				EffectiveDate:     effDate,
				Translations:      transJSON,
				PublicationDigest: digest,
				VariableSnapshot:  snapJSON,
				ActorID:           app.Current(ctx).ID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.AuditEvent{}, app.Conflict()
			}
			if err != nil {
				return app.AuditEvent{}, err
			}
			detail, err = toAdminDetail(row.ID, row.Slug, row.Version, row.Status, row.RequireReread, row.EffectiveDate, row.Translations, row.VariableSnapshot, row.PublicationDigest, row.PublishedAt, row.PublishedBy, row.Revision, row.CreatedAt, row.UpdatedAt)
			return app.AuditEvent{
				Action: "legal.version.publish",
				Kind:   "legal_document_version",
				Target: in.Slug + ":" + in.Version,
				Scope:  app.GlobalScope,
				After:  map[string]any{"digest": digest, "effective_date": effStr},
			}, err
		})
		return reply(detail, err)
	})

	app.Register(a, op("POST", adminBase+"/documents/{slug}/versions/{version}/archive", "archiveAdminLegalVersion"), adminPolicy, func(ctx context.Context, in *struct {
		Slug    string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
		Version string `path:"version" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"`
		Body    struct {
			app.ExpectedRevision
			app.ReasonInput
		}
	}) (*out[AdminLegalVersionDetail], error) {
		var detail AdminLegalVersionDetail
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			required, err := q.LockLegalDocument(ctx, in.Slug)
			if err != nil {
				return app.AuditEvent{}, err
			}
			locked, err := q.LockLegalDocumentVersion(ctx, sqlc.LockLegalDocumentVersionParams{Slug: in.Slug, Version: in.Version})
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Reason); err != nil {
				return app.AuditEvent{}, err
			}
			if locked.Status != "published" || locked.Revision != in.Body.Expected {
				return app.AuditEvent{}, app.Conflict()
			}
			row, err := q.ArchiveLegalVersion(ctx, sqlc.ArchiveLegalVersionParams{
				Slug:     in.Slug,
				Version:  in.Version,
				Expected: in.Body.Expected,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.AuditEvent{}, app.Conflict()
			}
			if err != nil {
				return app.AuditEvent{}, err
			}
			// The document row serializes this post-write check with other archive/publish operations.
			if required {
				remaining, err := q.ResolveLegalVersions(ctx, sqlc.ResolveLegalVersionsParams{Slug: in.Slug})
				if err != nil {
					return app.AuditEvent{}, err
				}
				if len(remaining) != 1 || remaining[0].Version == "" {
					return app.AuditEvent{}, app.Conflict()
				}
			}
			detail, err = toAdminDetail(row.ID, row.Slug, row.Version, row.Status, row.RequireReread, row.EffectiveDate, row.Translations, row.VariableSnapshot, row.PublicationDigest, row.PublishedAt, row.PublishedBy, row.Revision, row.CreatedAt, row.UpdatedAt)
			return app.AuditEvent{
				Action: "legal.version.archive",
				Kind:   "legal_document_version",
				Target: in.Slug + ":" + in.Version,
				Scope:  app.GlobalScope,
				After:  map[string]any{"status": "archived", "revision": row.Revision},
			}, err
		})
		return reply(detail, err)
	})

	// --- Admin Legal Variables CRUD ---
	app.Register(a, op("GET", adminBase+"/variables", "listAdminLegalVariables"), adminPolicy, func(ctx context.Context, _ *struct{}) (*out[[]LegalVariable], error) {
		rows, err := a.Queries().ListLegalVariables(ctx)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		items := make([]LegalVariable, 0, len(rows))
		for _, r := range rows {
			items = append(items, LegalVariable{
				Key:         r.Key,
				Description: r.Description,
				Value:       r.Value,
				Revision:    r.Revision,
				UpdatedBy:   r.UpdatedBy,
				UpdatedAt:   r.UpdatedAt.Time,
			})
		}
		return reply(items, nil)
	})

	app.Register(a, op("POST", adminBase+"/variables", "createAdminLegalVariable"), adminPolicy, func(ctx context.Context, in *struct {
		Body struct {
			Key         string `json:"key" minLength:"1" maxLength:"64"`
			Description string `json:"description" minLength:"1" maxLength:"512"`
			Value       string `json:"value" maxLength:"4096"`
			app.ReasonInput
		}
	}) (*out[LegalVariable], error) {
		key := strings.TrimSpace(in.Body.Key)
		if !varKeyPattern.MatchString(key) || key == "document_version" || key == "effective_date" || strings.TrimSpace(in.Body.Description) == "" {
			return nil, app.Invalid()
		}
		var item LegalVariable
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (app.AuditEvent, error) {
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Reason); err != nil {
				return app.AuditEvent{}, err
			}
			row, err := sqlc.New(tx).CreateLegalVariable(ctx, sqlc.CreateLegalVariableParams{
				Key:         key,
				Description: strings.TrimSpace(in.Body.Description),
				Value:       in.Body.Value,
				ActorID:     app.Current(ctx).ID,
			})
			if err != nil {
				return app.AuditEvent{}, err
			}
			item = LegalVariable{
				Key:         row.Key,
				Description: row.Description,
				Value:       row.Value,
				Revision:    row.Revision,
				UpdatedBy:   row.UpdatedBy,
				UpdatedAt:   row.UpdatedAt.Time,
			}
			return app.AuditEvent{
				Action: "legal.variable.create",
				Kind:   "legal_variable",
				Target: row.Key,
				Scope:  app.GlobalScope,
				After:  item,
			}, nil
		})
		return reply(item, err)
	})

	app.Register(a, op("PUT", adminBase+"/variables/{key}", "updateAdminLegalVariable"), adminPolicy, func(ctx context.Context, in *struct {
		Key  string `path:"key" pattern:"^[a-z][a-z0-9_]{0,63}$"`
		Body struct {
			app.ExpectedRevision
			app.ReasonInput
			Description string `json:"description" minLength:"1" maxLength:"512"`
			Value       string `json:"value" maxLength:"4096"`
		}
	}) (*out[LegalVariable], error) {
		if strings.TrimSpace(in.Body.Description) == "" {
			return nil, app.Invalid()
		}
		var item LegalVariable
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			before, err := q.LockLegalVariable(ctx, in.Key)
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Reason); err != nil {
				return app.AuditEvent{}, err
			}
			if before.Revision != in.Body.Expected {
				return app.AuditEvent{}, app.Conflict()
			}
			row, err := q.UpdateLegalVariable(ctx, sqlc.UpdateLegalVariableParams{
				Key:         in.Key,
				Description: strings.TrimSpace(in.Body.Description),
				Value:       in.Body.Value,
				ActorID:     app.Current(ctx).ID,
				Expected:    in.Body.Expected,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.AuditEvent{}, app.Conflict()
			}
			if err != nil {
				return app.AuditEvent{}, err
			}
			item = LegalVariable{
				Key:         row.Key,
				Description: row.Description,
				Value:       row.Value,
				Revision:    row.Revision,
				UpdatedBy:   row.UpdatedBy,
				UpdatedAt:   row.UpdatedAt.Time,
			}
			return app.AuditEvent{
				Action: "legal.variable.update",
				Kind:   "legal_variable",
				Target: row.Key,
				Scope:  app.GlobalScope,
				Before: before,
				After:  item,
			}, nil
		})
		return reply(item, err)
	})

	app.Register(a, op("DELETE", adminBase+"/variables/{key}", "deleteAdminLegalVariable"), adminPolicy, func(ctx context.Context, in *struct {
		Key  string `path:"key" pattern:"^[a-z][a-z0-9_]{0,63}$"`
		Body *app.ReasonInput
	}) (*struct{}, error) {
		err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			before, err := q.LockLegalVariable(ctx, in.Key)
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Value()); err != nil {
				return app.AuditEvent{}, err
			}
			n, err := q.DeleteLegalVariable(ctx, in.Key)
			if err != nil {
				return app.AuditEvent{}, err
			}
			if n != 1 {
				return app.AuditEvent{}, app.NotFound()
			}
			return app.AuditEvent{
				Action: "legal.variable.delete",
				Kind:   "legal_variable",
				Target: in.Key,
				Scope:  app.GlobalScope,
				Before: before,
				After:  map[string]any{"deleted": true},
			}, nil
		})
		return &struct{}{}, err
	})
}

type pruneConsentArchiveArgs struct{}

func (pruneConsentArchiveArgs) Kind() string { return "prune_legal_consent_archive" }

type pruneConsentArchiveWorker struct {
	river.WorkerDefaults[pruneConsentArchiveArgs]
	pool *pgxpool.Pool
}

func (w *pruneConsentArchiveWorker) Work(ctx context.Context, _ *river.Job[pruneConsentArchiveArgs]) error {
	return app.PurgeBatches(ctx, sqlc.New(w.pool).PruneExpiredLegalConsentArchive)
}

func (*Extension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	river.AddWorker(w, &pruneConsentArchiveWorker{pool: pool})
	return nil
}

func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	job := river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
		return pruneConsentArchiveArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: 24 * time.Hour}}
	}, nil)
	return []*river.PeriodicJob{job}, nil
}
