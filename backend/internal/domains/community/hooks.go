package community

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (*Extension) Search(ctx context.Context, q *sqlc.Queries, p sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	if p.Department != "" || p.Kind != "post" && p.Kind != "all" {
		return nil, nil
	}
	rows, err := q.SearchPosts(ctx, sqlc.SearchPostsParams{
		AllowedScopes: p.AllowedScopes, School: p.School, Campus: p.Campus, Department: p.Department,
		Query: p.Query, Words: p.Words, Kind: p.Kind, PageSize: p.PageSize,
		LastRank: p.LastRank, LastLabel: p.LastLabel, LastID: p.LastID, LastKind: p.LastKind,
	})
	hits := make([]sqlc.SearchCatalogRow, len(rows))
	for i, r := range rows {
		hits[i] = sqlc.SearchCatalogRow(r)
	}
	return hits, err
}
func (*Extension) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	q := sqlc.New(tx)
	if p.Source == p.Target || p.Kind != "teacher" && p.Kind != "course" {
		return nil
	}
	// Complete both lock sets before updating any tasks. A data-modifying
	// CTE can otherwise start returning posts before it has read the comments.
	posts, err := q.LockLinkedCommunityPosts(ctx, sqlc.LockLinkedCommunityPostsParams{Kind: p.Kind, Source: p.Source, Sid: p.Sid})
	if err != nil || posts == 0 {
		return err
	}
	if p.Kind == "teacher" {
		err = q.LockTeacherCommunityComments(ctx, sqlc.LockTeacherCommunityCommentsParams{Kind: p.Kind, Source: p.Source, Sid: p.Sid, Campus: p.Campus})
	} else {
		err = q.LockCourseCommunityComments(ctx, sqlc.LockCourseCommunityCommentsParams{Kind: p.Kind, Source: p.Source, Sid: p.Sid, Campus: p.Campus})
	}
	if err != nil {
		return err
	}
	// Catalog redirection runs after these listeners. Only follow a matching original campus.
	return moderation.UpdateTasks(tx, func() error {
		if p.Kind == "teacher" {
			return q.MoveTeacherCommunityLinks(ctx, sqlc.MoveTeacherCommunityLinksParams{
				Target: p.Target,
				Campus: p.Campus,
				Kind:   p.Kind,
				Source: p.Source,
				Sid:    p.Sid,
			})
		}
		return q.MoveCourseCommunityLinks(ctx, sqlc.MoveCourseCommunityLinksParams{
			Target: p.Target,
			Campus: p.Campus,
			Kind:   p.Kind,
			Source: p.Source,
			Sid:    p.Sid,
		})
	})
}
func (e *Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	// Include liked threads and parents of affected comments in the same
	// ordered lock set as LockTargets, before touching images or replies.
	q := sqlc.New(tx)
	if err := q.LockUserCommunityPosts(ctx, uid); err != nil {
		return err
	}
	if err := q.LockUserCommunityComments(ctx, uid); err != nil {
		return err
	}
	if err := q.DetachUserCommunityImages(ctx, uid); err != nil {
		return err
	}
	if err := q.RemoveUserCommunityLikes(ctx, uid); err != nil {
		return err
	}
	links, err := app.ClosingCommunityLinks(ctx, tx, uid)
	if err != nil {
		return err
	}
	if err := q.WithdrawUserCommunityPosts(ctx, uid); err != nil {
		return err
	}
	for _, event := range links {
		if err = e.api.NotifyContentLifecycle(ctx, tx, event); err != nil {
			return err
		}
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.CloseCommunityTasks(ctx, uid)
	})
}
func (*Extension) Seed(ctx context.Context, p *pgxpool.Pool) error {
	return sqlc.New(p).SeedCommunity(ctx)
}
