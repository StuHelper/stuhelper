package appcore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type closureBlock struct {
	*Problem
	reason string
}

// ClosureBlocked gives an extension a stable, non-personal reason code for the
// administrator. Never persist raw exception messages or request data.
func ClosureBlocked(reason string) error {
	if !extIdentPattern.MatchString(reason) {
		return Conflict()
	}
	return &closureBlock{Problem: Conflict(), reason: reason}
}

func (b *closureBlock) Unwrap() error { return b.Problem }

// PrecheckClosure is called with the system role and the active account locked.
func (a *API) PrecheckClosure(ctx context.Context, tx pgx.Tx, uid string) error {
	_, err := precheckClosure(ctx, tx, a.extensions, uid)
	return err
}

func precheckClosure(ctx context.Context, tx pgx.Tx, extensions []Extension, uid string) (string, error) {
	for _, e := range extensions {
		if h, ok := e.(ClosurePrechecker); ok {
			if err := h.ClosurePrecheck(ctx, tx, uid); err != nil {
				return e.Capability() + ".precheck", err
			}
		}
	}
	return "", nil
}

// RetryBlockedClosure uses the worker's exact preconditions and cleanup sequence.
// A retry never bypasses a blocker, even for the global administrator.
func (a *API) RetryBlockedClosure(ctx context.Context, uid, reason string) error {
	_, blocker, err := finalizeClosure(ctx, a.Pool(), a.extensions, uid, &reason)
	if err != nil {
		return ResourceError(err)
	}
	return blocker
}

// Only a committed business conflict is a blocker. A failed write, audit or
// commit must remain retryable even if another account in this batch blocked.
func finalizeClosure(ctx context.Context, pool *pgxpool.Pool, ext []Extension, uid string, retryReason *string) (finalized bool, blocker error, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		roleID, err := q.LockSuperAdminRole(ctx)
		if err != nil {
			return err
		}
		state, err := q.LockClosure(ctx, uid)
		if err != nil {
			return err
		}
		if retryReason != nil {
			actor, err := AuthorizeInTx(ctx, tx, "users.manage", GlobalScope, *retryReason)
			if err != nil {
				return err
			}
			if !actor.IsSuperAdmin {
				return Forbidden()
			}
			if state.Status != "closing" || !state.Expired || state.ClosureBlockedReason == "" {
				return Conflict()
			}
			if err := InsertAudit(ctx, tx, actor.ID, AuditEvent{Action: "account.closure.admin_retry", Kind: "user", Target: uid, Scope: GlobalScope, Reason: *retryReason, Before: map[string]string{"blocker": state.ClosureBlockedReason}}); err != nil {
				return err
			}
		}
		if state.Status != "closing" || !state.Expired || (retryReason == nil && state.ClosureBlockedReason != "") {
			return nil
		}

		// Savepoint retains both outer locks while rolling back every domain's
		// partial cleanup before committing a sanitized blocker and its audit.
		stage := "account.last_admin"
		err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			if err := GuardGlobalAdmin(ctx, sp, roleID, uid); err != nil {
				return err
			}
			var checkErr error
			if stage, checkErr = precheckClosure(ctx, sp, ext, uid); checkErr != nil {
				return checkErr
			}
			stage = "account.finalize"
			return closeAccount(ctx, sp, ext, uid, &stage)
		})
		if err == nil {
			finalized = true
			return nil
		}
		var status interface{ GetStatus() int }
		if !errors.As(ResourceError(err), &status) || status.GetStatus() != http.StatusConflict {
			return err
		}
		blocker = ResourceError(err)
		var coded *closureBlock
		if errors.As(err, &coded) {
			stage += "." + coded.reason
		}
		n, err := q.MarkClosureBlocked(ctx, sqlc.MarkClosureBlockedParams{Uid: uid, Reason: stage})
		if err != nil || n == 0 {
			return err
		}
		return InsertAudit(ctx, tx, uid, AuditEvent{Action: "account.closure.blocked", Kind: "user", Target: uid, Scope: GlobalScope, Reason: stage, After: map[string]string{"status": "closing", "blocker": stage}})
	})
	if err != nil {
		return false, nil, err
	}
	if !finalized {
		return false, blocker, nil
	}
	for _, e := range ext {
		if hook, ok := e.(ClosureFinalizer); ok {
			if cleanupErr := hook.AfterClosure(ctx, pool, uid); cleanupErr != nil {
				slog.ErrorContext(ctx, "deferred account cleanup failed", "module", e.Capability(), "cause_type", fmt.Sprintf("%T", cleanupErr))
			}
		}
	}
	return true, nil, nil
}

func closeAccount(ctx context.Context, tx pgx.Tx, ext []Extension, uid string, stage *string) error {
	q := sqlc.New(tx)
	n, err := q.FinalizeClosure(ctx, uid)
	if err != nil {
		return err
	}
	if n != 1 {
		return Conflict()
	}
	for _, remove := range []func(context.Context, string) error{q.DeleteUserIdentities, q.DeleteUserExchangeCodes, q.RevokeUserSessions, q.DeleteUserBindings} {
		if err := remove(ctx, uid); err != nil {
			return err
		}
	}
	if err := runContentHooks(tx, ext, func(c ClosureCleaner, tx pgx.Tx) error {
		if e, ok := c.(Extension); ok {
			*stage = e.Capability() + ".cleanup"
		}
		return c.CloseAccount(ctx, tx, uid)
	}); err != nil {
		return err
	}
	return InsertAudit(ctx, tx, uid, AuditEvent{
		Action: "account.closure.finalized", Kind: "user", Target: uid,
		Reason: "cooling period elapsed", Scope: GlobalScope,
		After: map[string]any{"status": "disabled"},
	})
}
