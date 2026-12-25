package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
)

type output[T any] struct{ Body T }

func op(method, path, id string) appcore.Operation {
	return appcore.Operation{Method: method, Path: path, OperationID: id}
}

type routes struct {
	*appcore.API
	storage objectstore.Store
	oidc    *oidcClient
}

type Extension struct {
	Storage objectstore.Store
	api     *appcore.API
}

func (*Extension) Capability() string { return "auth" }
func (e *Extension) Register(api *appcore.API) {
	e.api = api
	a := &routes{API: api, storage: e.Storage}
	a.profileRoutes()
	a.accessRoutes()
	a.adminUserRoutes()
}

// CloseAccount archives active legal consents for 3 years under an anonymized account_ref,
// clears reading attempts/confirmations, releases avatar media assets, and closes profile moderation tasks.
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	sum := sha256.Sum256([]byte("stuhelper:consent-archive:v1:" + uid))
	accountRef := hex.EncodeToString(sum[:])
	if err := q.ArchiveClosedLegalConsents(ctx, sqlc.ArchiveClosedLegalConsentsParams{
		AccountRef: accountRef,
		Uid:        uid,
	}); err != nil {
		return err
	}
	if err := q.DeleteUserLegalConsents(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteUserReadingAttempts(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteUserReadingConfirmations(ctx, uid); err != nil {
		return err
	}
	if err := attachment.Release(ctx, tx, uid, "identity", uid); err != nil {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.CloseProfileTasks(ctx, uid)
	})
}

type OIDC struct{}

func (*OIDC) Capability() string            { return "auth.oidc" }
func (*OIDC) Enabled(c appcore.Config) bool { return c.OIDCIssuer != "" }
func (*OIDC) Register(api *appcore.API) {
	a := &routes{API: api}
	if err := a.configureOIDC(); err != nil {
		api.FailRegistration(err)
		return
	}
	a.oidcRoutes()
}
