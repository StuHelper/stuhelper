package appcore

import (
	"cmp"
	"context"
	"slices"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
)

type PeriodicJobRegistrar interface {
	PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig)
}
type ClosureCleaner interface {
	CloseAccount(context.Context, pgx.Tx, string) error
}

// ClosureFinalizer is called after commit. A failure cannot undo anonymization.
type ClosureFinalizer interface {
	AfterClosure(context.Context, *pgxpool.Pool, string) error
}
type ConfigValidator interface{ Validate() error }
type LifecycleRegistrar interface{ Lifecycle(fx.Lifecycle) }

func (b *Builder) ValidateConfig(c Config) error {
	if err := ValidateConfig(c); err != nil {
		return err
	}
	for _, ext := range b.compose(c) {
		if v, ok := ext.(ConfigValidator); ok {
			if err := v.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}
func registerLifecycle(lc fx.Lifecycle, a *API) {
	for _, ext := range a.extensions {
		if v, ok := ext.(LifecycleRegistrar); ok {
			v.Lifecycle(lc)
		}
	}
	for _, v := range a.lifecycleHooks {
		v.Lifecycle(lc)
	}
}

type CatalogListener interface {
	MoveCatalog(context.Context, pgx.Tx, sqlc.MoveReviewTargetsParams) error
}

// Take content locks in builder order before any cross-domain task updates.
func runContentHooks[T any](tx pgx.Tx, extensions []Extension, run func(T, pgx.Tx) error) error {
	ordered := &moderation.ContentTx{Tx: tx}
	for _, ext := range extensions {
		if hook, ok := ext.(T); ok {
			if err := run(hook, ordered); err != nil {
				return err
			}
		}
	}
	return ordered.Finish()
}

func (a *API) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	return runContentHooks(tx, a.extensions, func(h CatalogListener, tx pgx.Tx) error {
		return h.MoveCatalog(ctx, tx, p)
	})
}

type SearchProvider interface {
	Search(context.Context, *sqlc.Queries, sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error)
}

func (a *API) Search(ctx context.Context, q *sqlc.Queries, p sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	var hits []sqlc.SearchCatalogRow
	for _, e := range a.extensions {
		if v, ok := e.(SearchProvider); ok {
			rows, err := v.Search(ctx, q, p)
			if err != nil {
				return nil, err
			}
			hits = append(hits, rows...)
		}
	}
	slices.SortFunc(hits, func(a, b sqlc.SearchCatalogRow) int {
		return cmp.Or(cmp.Compare(a.Relevance, b.Relevance), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Kind, b.Kind))
	})
	return hits, nil
}
