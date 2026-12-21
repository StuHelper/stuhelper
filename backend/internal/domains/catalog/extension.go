package catalog

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5/pgxpool"
)

type output[T any] struct{ Body T }

func op(method, path, id string) appcore.Operation {
	return appcore.Operation{Method: method, Path: path, OperationID: id}
}

type Extension struct {
	MinimumReviews func(context.Context, *sqlc.Queries, string) (int, error)
}

type routes struct {
	*appcore.API
	*Extension
}

func (*Extension) Capability() string { return "catalog" }
func (e *Extension) Register(api *appcore.API) {
	a := &routes{API: api, Extension: e}
	a.catalogRoutes()
}
func (*Extension) Seed(ctx context.Context, p *pgxpool.Pool) error { return Seed(ctx, p) }

func (*SearchExtension) Search(ctx context.Context, q *sqlc.Queries, params sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	return q.SearchCatalog(ctx, params)
}
