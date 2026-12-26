package overview

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

const readPermission = "admin.overview.read"

type Extension struct{}

func (*Extension) Capability() string { return "overview" }

type out[T any] struct{ Body T }

type overviewInput struct {
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

func (in *overviewInput) AuthorizationScope() app.Scope {
	return app.SchoolScope(in.School)
}

type OverviewResponse struct {
	Cards           []app.OverviewCard `json:"cards" nullable:"false"`
	OldestPendingAt *time.Time         `json:"oldest_pending_at,omitempty"`
	Capabilities    []string           `json:"capabilities" nullable:"false"`
}

func closureCard(count int64) app.OverviewCard {
	return app.OverviewCard{
		Key:       "closures.actionable",
		Count:     count,
		RoutePath: "/closures",
	}
}

func considerOldest(cur **time.Time, candidate *time.Time) {
	if candidate == nil {
		return
	}
	if *cur == nil || candidate.Before(**cur) {
		t := *candidate
		*cur = &t
	}
}

func (*Extension) Register(a *app.API) {
	policy := app.AdminPolicy(readPermission, app.ScopeScoped)
	app.Register(a, app.Operation{Method: "GET", Path: "/api/v1/admin/overview", OperationID: "getAdminOverview"}, policy, func(ctx context.Context, in *overviewInput) (*out[OverviewResponse], error) {
		actor := app.CurrentSession(ctx)
		var resp OverviewResponse
		resp.Cards = []app.OverviewCard{}
		resp.Capabilities = []string{}

		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			seenKeys := map[string]bool{}
			addCard := func(c app.OverviewCard) error {
				if c.Key == "" || seenKeys[c.Key] {
					return fmt.Errorf("duplicate or empty overview card key %q", c.Key)
				}
				seenKeys[c.Key] = true
				resp.Cards = append(resp.Cards, c)
				return nil
			}

			// 1. Moderation waiting tasks per permitted module.
			modScope := &app.ModerationScope{School: in.School}
			if modScope.Restrict(actor.Grants, "moderation.decide") {
				var modules []string
				allModules := false
				for _, g := range actor.Grants {
					if g.Permission != "moderation.decide" || g.GroupID != "*" {
						continue
					}
					if g.School != "*" && g.School != app.Dimension(in.School) {
						continue
					}
					if g.Module == "*" {
						allModules = true
						modules = nil
						break
					}
					if !slices.Contains(modules, g.Module) {
						modules = append(modules, g.Module)
					}
				}
				rows, err := q.CoreOverviewModerationStats(ctx, sqlc.CoreOverviewModerationStatsParams{
					School:     in.School,
					AllModules: allModules,
					Modules:    modules,
				})
				if err != nil {
					return err
				}
				for _, r := range rows {
					if err := addCard(app.OverviewCard{
						Key:       "moderation." + r.Module,
						Count:     r.WaitingCount,
						RoutePath: "/moderation/queue?module=" + r.Module,
						Danger:    r.WaitingCount > 0 && r.OldestPendingAt.Valid && time.Since(r.OldestPendingAt.Time) > 24*time.Hour,
					}); err != nil {
						return err
					}
					if r.OldestPendingAt.Valid {
						t := r.OldestPendingAt.Time
						considerOldest(&resp.OldestPendingAt, &t)
					}
				}
			}

			// 2. Global governance queues gated by caller permissions.
			if in.School == "" {
				canUsers := actor.Allows("users.read", app.GlobalScope)
				canFeedback := actor.Allows("feedback.read", app.GlobalScope)
				canOpen := actor.Allows("open_platform.manage", app.GlobalScope)
				if canUsers || canFeedback || canOpen {
					counts, err := q.CoreOverviewGlobalCounts(ctx)
					if err != nil {
						return err
					}
					if canUsers {
						if err := addCard(closureCard(counts.ClosingAccounts)); err != nil {
							return err
						}
						if counts.OldestClosingAt.Valid {
							t := counts.OldestClosingAt.Time
							considerOldest(&resp.OldestPendingAt, &t)
						}
					}
					if canFeedback {
						if err := addCard(app.OverviewCard{
							Key:       "feedback.open",
							Count:     counts.OpenFeedbackTickets,
							RoutePath: "/feedback",
							Danger:    counts.OpenFeedbackTickets > 0 && counts.OldestFeedbackAt.Valid && time.Since(counts.OldestFeedbackAt.Time) > 48*time.Hour,
						}); err != nil {
							return err
						}
						if counts.OldestFeedbackAt.Valid {
							t := counts.OldestFeedbackAt.Time
							considerOldest(&resp.OldestPendingAt, &t)
						}
					}
					if canOpen {
						if err := addCard(app.OverviewCard{
							Key:       "open_platform.pending_apps",
							Count:     counts.PendingOauthApps,
							RoutePath: "/open-platform",
							Danger:    false,
						}); err != nil {
							return err
						}
						if counts.OldestOauthAppAt.Valid {
							t := counts.OldestOauthAppAt.Time
							considerOldest(&resp.OldestPendingAt, &t)
						}
						if err := addCard(app.OverviewCard{
							Key:       "open_platform.overdue_notices",
							Count:     counts.OverdueOauthNotices,
							RoutePath: "/open-platform",
							Danger:    counts.OverdueOauthNotices > 0,
						}); err != nil {
							return err
						}
						if counts.OldestOverdueNoticeAt.Valid {
							t := counts.OldestOverdueNoticeAt.Time
							considerOldest(&resp.OldestPendingAt, &t)
						}
					}
				}
			}

			// 3. Registered OverviewProvider extensions.
			for _, provider := range a.OverviewProviders() {
				cards, oldest, err := provider.OverviewCards(ctx, tx, actor, in.School)
				if err != nil {
					return err
				}
				for _, c := range cards {
					if err := addCard(c); err != nil {
						return err
					}
				}
				considerOldest(&resp.OldestPendingAt, oldest)
			}
			return nil
		})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		resp.Capabilities = a.EnabledCapabilities()
		return &out[OverviewResponse]{resp}, nil
	})
}
