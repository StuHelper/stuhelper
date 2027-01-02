package storage

import (
	"context"
	"errors"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type StorageIntake struct {
	External   bool  `json:"external_admissions"`
	Restricted bool  `json:"restricted_intake"`
	Revision   int32 `json:"revision" minimum:"1"`
}
type intakeChange struct {
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body struct {
		StorageIntake
		app.ReasonInput
	}
}
type intakeResponse struct{ Body StorageIntake }

func registerIntake(a *app.API) {
	const path = "/api/v1/admin/storage/intake"
	app.Register(a, app.Operation{Method: "GET", Path: path, OperationID: "storageIntake"}, app.AdminPolicy("storage.read", app.ScopeGlobal), func(ctx context.Context, _ *struct{}) (*intakeResponse, error) {
		r, err := a.Queries().ReadStorageIntake(ctx)
		return &intakeResponse{StorageIntake{r.ExternalAdmissions, r.RestrictedIntake, r.Revision}}, err
	})
	policy := app.AdminPolicy("storage.manage", app.ScopeGlobal)
	policy.Guard = app.Protected
	app.Register(a, app.Operation{Method: "PUT", Path: path, OperationID: "setStorageIntake"}, policy, func(ctx context.Context, in *intakeChange) (*intakeResponse, error) {
		uid := app.Current(ctx).ID
		b := in.Body
		authorize := func(tx pgx.Tx) error {
			_, err := app.AuthorizeInTx(ctx, tx, "storage.manage", app.GlobalScope, b.Value())
			return err
		}
		res, err := app.RunAuthorized(ctx, app.ReplayOptions{Pool: a.Pool(), Key: in.Key, Scope: "storage.intake:" + uid, Request: b, Authorize: authorize}, func(tx pgx.Tx) (StorageIntake, error) {
			q := sqlc.New(tx)
			changed, err := q.UpdateStorageIntake(ctx, sqlc.UpdateStorageIntakeParams{ExternalAdmissions: b.External, RestrictedIntake: b.Restricted, Revision: b.Revision})
			if errors.Is(err, pgx.ErrNoRows) {
				return StorageIntake{}, app.Conflict()
			}
			if err != nil {
				return StorageIntake{}, err
			}
			if err = authorize(tx); err != nil {
				return StorageIntake{}, err
			}
			next := StorageIntake{changed.ExternalAdmissions, changed.RestrictedIntake, changed.Revision}
			return next, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: "storage.intake.changed", Kind: "storage", Target: "global", Reason: b.Value(), Scope: app.GlobalScope, After: next})
		})
		return &intakeResponse{res}, err
	})
}
