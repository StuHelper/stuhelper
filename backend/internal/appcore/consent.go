package appcore

import (
	"context"
	"errors"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
)

// ErrConsentRequired signals that the authenticated user must accept current terms.
var ErrConsentRequired = errors.New("consent required")

type Terms struct {
	DocumentKey string `json:"document_key"`
	Version     string `json:"version"`
	Accepted    bool   `json:"accepted"`
}

func (a *API) terms(ctx context.Context, uid string) (Terms, error) {
	version, err := GlobalPolicy(ctx, a.store, TermsVersion)
	if err != nil {
		return Terms{}, err
	}
	ok, err := a.store.queries.Accepted(ctx, sqlc.AcceptedParams{Uid: uid, Version: version})
	return Terms{DocumentKey: "terms", Version: version, Accepted: ok}, err
}

func (a *API) checkTerms(ctx context.Context, uid string) error {
	terms, err := a.terms(ctx, uid)
	if err != nil {
		return err
	}
	if !terms.Accepted {
		return ErrConsentRequired
	}
	return nil
}

func (a *API) consentProblem(ctx context.Context, p Principal) *Problem {
	var err error
	if a.consent != nil {
		err = a.consent.CheckConsent(ctx, p)
	} else {
		err = a.checkTerms(ctx, p.ID)
	}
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
	return ServerError(ctx, 503, "consent", err)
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
			return nil, Conflict()
		}
		if err = a.store.queries.Accept(ctx, sqlc.AcceptParams{Uid: uid, Version: terms.Version}); err != nil {
			return nil, err
		}
		terms.Accepted = true
		return &output[Terms]{terms}, nil
	})
}
