package app

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
)

type Terms struct {
	DocumentKey string `json:"document_key"`
	Version     string `json:"version"`
	Accepted    bool   `json:"accepted"`
}

func (a *API) terms(ctx context.Context, uid string) (Terms, error) {
	version, err := globalPolicy(ctx, a.store, termsVersion)
	if err != nil {
		return Terms{}, err
	}
	ok, err := a.store.queries.Accepted(ctx, sqlc.AcceptedParams{Uid: uid, Version: version})
	return Terms{DocumentKey: "terms", Version: version, Accepted: ok}, err
}

func (a *API) CheckConsent(ctx context.Context, p Principal) error {
	if p.ID == "" {
		return forbidden()
	}
	terms, err := a.terms(ctx, p.ID)
	if err != nil {
		return serverError(503, "consent", err)
	}
	if !terms.Accepted {
		return NewError(403, "consent_required", "Consent required")
	}
	return nil
}

func (a *API) consentProblem(ctx context.Context, p Principal) *Problem {
	err := a.consent.CheckConsent(ctx, p)
	if err == nil {
		return nil
	}
	if problem, ok := err.(*Problem); ok && problem.Status >= 500 {
		return problem
	}
	return NewError(403, "consent_required", "Consent required")
}

type acceptInput struct {
	Body struct {
		DocumentKey string `json:"document_key,omitempty" enum:"terms"`
		Version     string `json:"version" minLength:"1" maxLength:"40"`
	}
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
		terms, err := a.terms(ctx, uid)
		if err != nil {
			return nil, err
		}
		if in.Body.Version != terms.Version {
			return nil, conflict()
		}
		if err = a.store.queries.Accept(ctx, sqlc.AcceptParams{Uid: uid, Version: terms.Version}); err != nil {
			return nil, err
		}
		terms.Accepted = true
		return &output[Terms]{terms}, nil
	})
}
