package appcore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

// PushGateway is optional. ProtectRegistration must produce an opaque protected
// routing handle locally. DispatchTx records delivery in the existing worker
// transaction and must not perform network I/O while the owner is locked.
type PushGateway interface {
	ProtectRegistration(string) ([]byte, error)
	DispatchTx(context.Context, pgx.Tx, []byte, PushEnvelope) error
}

type PushEnvelope struct {
	Version       int    `json:"version"`
	OpaqueEventID string `json:"opaqueEventId"`
	EventType     string `json:"eventType"`
}

type pushInput struct {
	Body struct {
		RegistrationToken string `json:"registration_token" minLength:"16" maxLength:"2048" pattern:"^[a-zA-Z0-9_+=.:-]+$"`
	}
}

func (a *API) pushRoutes() {
	const path = "/api/v1/auth/sessions/current/push"
	policy := RoutePolicy{Auth: Member, Guard: Protected, Consent: Required, Cache: CacheNoStore}
	Register(a, op("PUT", path, "bindNativePush"), policy, func(ctx context.Context, in *pushInput) (*struct{}, error) {
		if a.cfg.Push == nil {
			return nil, NotFound()
		}
		return nil, a.setPush(ctx, in.Body.RegistrationToken)
	})
	Register(a, op("DELETE", path, "unbindNativePush"), MemberExempt(None), func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, a.setPush(ctx, "")
	})
}

func (a *API) setPush(ctx context.Context, token string) error {
	s := CurrentSession(ctx)
	return pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		mode := UserAllowClosing
		if token != "" {
			mode = UserActiveOnly
		}
		if err := LockUserInTx(ctx, tx, s.ID, mode); err != nil {
			return err
		}
		var handle []byte
		if token != "" {
			terms, err := a.termsWithQueries(ctx, q, s.ID)
			if err != nil {
				return err
			}
			if !terms.Accepted {
				return Forbidden()
			}
			handle, err = a.cfg.Push.ProtectRegistration(token)
			if err != nil || len(handle) == 0 || len(handle) > 4096 {
				return errors.New("push registration unavailable")
			}
		}
		n, err := q.SetPushRegistration(ctx, sqlc.SetPushRegistrationParams{Sid: s.sessionID, Uid: s.ID, Handle: handle})
		if err == nil && n != 1 {
			return Forbidden()
		}
		return err
	})
}

// Called only for newly inserted or aggregated inbox events, while the same
// owner lock serializes dispatch with opt-out, family revocation and closure.
func DispatchPushTx(ctx context.Context, tx pgx.Tx, gateway PushGateway, uid string) error {
	if gateway == nil {
		return nil
	}
	q := sqlc.New(tx)
	handles, err := q.ActivePushRegistrations(ctx, uid)
	if err != nil || len(handles) == 0 {
		return err
	}
	terms, err := requiredConsents(ctx, q, uid)
	if err != nil {
		return err
	}
	for _, term := range terms {
		if !term.Accepted {
			return nil
		}
	}
	var id [16]byte
	rand.Read(id[:])
	envelope := PushEnvelope{Version: 1, OpaqueEventID: hex.EncodeToString(id[:]), EventType: "inbox_changed"}
	for _, handle := range handles {
		if err := gateway.DispatchTx(ctx, tx, handle, envelope); err != nil {
			return errors.New("push dispatch unavailable")
		}
	}
	return nil
}
