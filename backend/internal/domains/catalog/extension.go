package catalog

import (
	"context"
	"github.com/StuHelper/stuhelper/backend/internal/academic"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5/pgxpool"
)

type output[T any] struct{ Body T }

func op(method, path, id string) appcore.Operation {
	return appcore.Operation{Method: method, Path: path, OperationID: id}
}

var (
	_ appcore.ModerationHandler    = (*Extension)(nil)
	_ appcore.CatalogListener      = (*Extension)(nil)
	_ appcore.OverviewProvider     = (*Extension)(nil)
	_ appcore.OpenDataProvider     = (*Extension)(nil)
	_ appcore.ClosureCleaner       = (*Extension)(nil)
	_ appcore.WorkerRegistrar      = (*Extension)(nil)
	_ appcore.PeriodicJobRegistrar = (*Extension)(nil)
)

type Extension struct {
	Recommendation func(context.Context, *sqlc.Queries, string) (academic.Recommendation, error)
	Storage        objectstore.Store
	api            *appcore.API
}

type routes struct {
	*appcore.API
	*Extension
}

func (*Extension) Capability() string { return "catalog" }
func (e *Extension) Register(api *appcore.API) {
	e.api = api
	api.RegisterTeacherHomepageSnapshotUpserter(e.upsertTeacherHomepageSnapshot)
	a := &routes{API: api, Extension: e}
	a.catalogRoutes()
	a.scheduleRoutes()
	a.teacherHomepageRoutes()
}
func (*Extension) Seed(ctx context.Context, p *pgxpool.Pool) error { return Seed(ctx, p) }

func (*SearchExtension) Search(ctx context.Context, q *sqlc.Queries, params sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	return q.SearchCatalog(ctx, params)
}
