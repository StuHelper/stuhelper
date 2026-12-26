package legal

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"
)

type EffectiveLegalVersion = app.EffectiveLegalVersion

// ResolveLegalVersion exposes the shared agreement resolver through the legal domain.
func ResolveLegalVersion(ctx context.Context, tx pgx.Tx, slug string) (EffectiveLegalVersion, error) {
	return app.ResolveLegalVersion(ctx, tx, slug)
}

type documentInput struct {
	Slug           string `path:"slug" pattern:"^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$"`
	Locale         string `query:"locale" maxLength:"16"`
	AcceptLanguage string `header:"Accept-Language"`
}

func currentDocument(ctx context.Context, q *sqlc.Queries, in *documentInput) (PublicLegalDocument, error) {
	v, err := app.ResolveLegalDocument(ctx, q, "", in.Slug)
	if err != nil {
		return PublicLegalDocument{}, app.ResourceError(err)
	}
	if v.Version == "" {
		return PublicLegalDocument{}, app.NotFound()
	}
	loc, fb := NegotiateLocale(in.Locale, in.AcceptLanguage)
	return toPublicDoc(sqlc.PlatformLegalDocument{Slug: v.Slug, Kind: v.Kind, RequiresConsent: v.RequiresConsent, RequiresReading: v.RequiresReading},
		sqlc.GetPublicLegalVersionRow{Version: v.Version, Status: "published", Translations: v.Translations, PublicationDigest: v.Digest, EffectiveDate: v.EffectiveDate, PublishedAt: v.PublishedAt}, loc, fb)
}

type documentOutput struct {
	Language string `header:"Content-Language"`
	Body     PublicLegalDocument
}

func registerCurrentDocuments(a *app.API) {
	origin := a.Config().SSOOrigin
	if err := a.Config().ValidateSSOOrigin(); err != nil {
		a.FailRegistration(err)
		return
	}
	const path = "/api/v1/legal/documents/{slug}"
	public := app.RoutePolicy{Auth: app.Public, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Exempt}
	app.Register(a, op("GET", path, "getPublicLegalDocument"), public, func(ctx context.Context, in *documentInput) (*documentOutput, error) {
		doc, err := currentDocument(ctx, a.Queries(), in)
		return &documentOutput{Language: doc.Locale, Body: doc}, err
	})
	html := op("GET", path+"/html", "getPublicLegalHTML")
	html.Responses = map[string]*huma.Response{"200": {Description: "Frozen document HTML", Content: map[string]*huma.MediaType{"text/html": {Schema: &huma.Schema{Type: "string"}}}}}
	app.Register(a, html, public, func(ctx context.Context, in *documentInput) (*huma.StreamResponse, error) {
		doc, err := currentDocument(ctx, a.Queries(), in)
		if err != nil {
			return nil, err
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			r, w := humachi.Unwrap(hctx)
			h := w.Header()
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Content-Language", doc.Locale)
			h.Set("Vary", "Origin, Accept-Language")
			h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'")
			if values := r.Header.Values("Origin"); origin != "" && len(values) == 1 && values[0] == origin {
				h.Set("Access-Control-Allow-Origin", origin)
			}
			_, _ = w.Write([]byte(doc.HTML))
		}}, nil
	})
}
