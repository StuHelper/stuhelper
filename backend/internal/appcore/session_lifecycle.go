package appcore

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type SessionTiming struct{ Idle, Absolute, Renew, Recheck, Grace time.Duration }

func (c Config) SessionTiming() SessionTiming {
	t := SessionTiming{720 * time.Hour, 2160 * time.Hour, 6 * time.Hour, 6 * time.Hour, time.Hour}
	if c.Timing != nil {
		t = *c.Timing
	}
	t.Renew = min(t.Renew, t.Idle/2)
	return t
}

func timingEnv() *SessionTiming {
	t := Config{}.SessionTiming()
	for key, target := range map[string]*time.Duration{"IDLE_TTL": &t.Idle, "ABSOLUTE_TTL": &t.Absolute, "RENEW_INTERVAL": &t.Renew, "RECHECK_INTERVAL": &t.Recheck, "RECHECK_GRACE": &t.Grace} {
		if raw := os.Getenv("STUHELPER_SESSION_" + key); raw != "" {
			d, err := time.ParseDuration(raw)
			if err != nil {
				d = -1
			}
			*target = d
		}
	}
	return &t
}

func (c Config) validateTiming() error {
	t := c.SessionTiming()
	if t.Idle < time.Second || t.Absolute < time.Second || t.Renew < time.Microsecond || t.Recheck < time.Microsecond || t.Grace < 0 {
		return errors.New("invalid session timing")
	}
	return nil
}

type SessionProvider interface {
	Review(context.Context, sqlc.ClaimRecheckRow) error
	EndSession(context.Context, sqlc.LogoutHintRow)
}

// ProviderTransport lets a server-side identity adapter share this API's
// selected route without exposing client credentials or the provider tokens.
func (a *API) ProviderTransport() http.RoundTripper {
	if p, ok := a.provider.(interface{ ProviderTransport() http.RoundTripper }); ok {
		return p.ProviderTransport()
	}
	return nil
}

func (a *API) SetSessionProvider(p SessionProvider) { a.provider = p }
func (a *API) SessionService(q *sqlc.Queries) auth.Service {
	t := a.cfg.SessionTiming()
	return auth.Service{Q: q, IdleUs: t.Idle.Microseconds(), AbsoluteUs: t.Absolute.Microseconds()}
}

func (a *API) StartLocalSession(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (string, string, error) {
	return a.SessionService(sqlc.New(tx)).Start(ctx, id)
}

func (a *API) checkProvider(ctx context.Context, gid string, confirmed pgtype.Timestamptz, now time.Time) error {
	t := a.cfg.SessionTiming()
	if !confirmed.Valid || now.Before(confirmed.Time.Add(t.Recheck)) {
		return nil
	}
	q := a.Queries()
	claim, err := q.ClaimRecheck(ctx, sqlc.ClaimRecheckParams{Gid: gid, UpstreamConfirmedAt: confirmed})
	if err == nil {
		review, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
		err = errors.New("no session provider")
		if a.provider != nil && claim.Issuer == a.cfg.OIDCIssuer {
			err = a.provider.Review(review, claim)
		}
		cancel()
		if err != nil {
			finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			denied := errors.Is(err, auth.ErrInvalidCredentials)
			err = q.FailRecheck(finish, sqlc.FailRecheckParams{GrantID: claim.GrantID, RecheckLeaseOwner: claim.RecheckLeaseOwner, Denied: denied})
			stop()
			if err != nil {
				return err
			}
			if denied {
				return pgx.ErrNoRows
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	h, err := q.GrantHealth(ctx, gid)
	if err != nil {
		return err
	}
	if !h.CheckedAt.Time.Before(h.UpstreamConfirmedAt.Time.Add(t.Recheck).Add(t.Grace)) {
		return errors.New("upstream confirmation expired")
	}
	return nil
}

func (a *API) maintainSession(ctx context.Context, u sqlc.LookupCookieRow) error {
	if err := a.checkProvider(ctx, u.GrantRef, u.UpstreamConfirmedAt, u.CheckedAt.Time); err != nil {
		return err
	}
	t := a.cfg.SessionTiming()
	if u.CheckedAt.Time.Sub(u.LastActiveAt.Time) < t.Renew {
		return nil
	}
	n, err := a.Queries().TouchGrant(ctx, sqlc.TouchGrantParams{Gid: u.GrantRef, Sid: u.SessionID, IdleUs: t.Idle.Microseconds(), RenewUs: t.Renew.Microseconds()})
	if err == nil && n == 0 {
		_, err = a.Queries().GrantHealth(ctx, u.GrantRef)
	}
	return err
}

func (a *API) logout(ctx context.Context, all bool) (*Cookies, error) {
	s := CurrentSession(ctx)
	var hint sqlc.LogoutHintRow
	ctx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := LockUserInTx(ctx, tx, s.ID, UserAllowClosing); err != nil {
			return err
		}
		q := sqlc.New(tx)
		var err error
		hint, err = q.LogoutHint(ctx, s.GrantID())
		if err != nil {
			return TokenError(err)
		}
		var n int64
		if all {
			n, err = q.AdminRevokeAllUserSessions(ctx, s.ID)
		} else {
			n, err = q.Logout(ctx, auth.Digest(s.token))
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return TokenError(pgx.ErrNoRows)
		}
		return InsertAudit(ctx, tx, s.ID, AuditEvent{Action: "auth.logout", Kind: "session", Target: s.sessionID, After: map[string]bool{"all": all}})
	})
	if err != nil {
		return nil, err
	}
	if a.provider != nil && len(hint.UpstreamTokensEnc) > 0 {
		notify, stop := context.WithTimeout(ctx, 250*time.Millisecond)
		defer stop()
		a.provider.EndSession(notify, hint)
	}
	return a.Cookies("", ""), nil
}
