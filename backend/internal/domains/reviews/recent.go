package reviews

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5/pgtype"
)

type recentInput struct {
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
}
type recentPosition struct {
	Updated pgtype.Timestamptz
	ID      string
}

func (a *routes) recent(ctx context.Context, scope, cursor string) (appcore.Codec[recentPosition], recentPosition, error) {
	codec := appcore.Codec[recentPosition]{Key: []byte(a.Config().CursorKey), Scope: scope + ":" + appcore.Current(ctx).ID, MaxBytes: 512}
	var pos recentPosition
	var err error
	if cursor != "" {
		pos, err = codec.Decode(cursor)
	}
	return codec, pos, err
}

type MyReviewVote struct {
	ReviewID  string `json:"review_id" format:"uuid"`
	ShortCode string `json:"short_code"`
	Vote      int16  `json:"vote"`
}
type ReviewVotesPage struct {
	Items      []MyReviewVote `json:"items" nullable:"false"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (a *routes) myVotes(ctx context.Context, in *recentInput) (*output[ReviewVotesPage], error) {
	codec, pos, err := a.recent(ctx, "review-votes", in.Cursor)
	if err != nil {
		return nil, err
	}
	rows, err := a.Queries().MyReviewVotes(ctx, sqlc.MyReviewVotesParams{Uid: appcore.Current(ctx).ID, LastID: pos.ID, LastUpdated: pos.Updated, PageSize: in.Limit + 1})
	if err != nil {
		return nil, contentError(err)
	}
	n := min(len(rows), int(in.Limit))
	page := ReviewVotesPage{Items: make([]MyReviewVote, n)}
	for i, r := range rows[:n] {
		page.Items[i] = MyReviewVote{ReviewID: r.ReviewID, ShortCode: r.ShortCode, Vote: r.Vote}
	}
	if len(rows) > n {
		last := rows[n-1]
		page.NextCursor, err = codec.Encode(recentPosition{last.UpdatedAt, last.ReviewID})
	}
	return contentOutput(page, err)
}

type ReviewDraftPage struct {
	Items      []ReviewDraft `json:"items" nullable:"false"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

func (a *routes) myDrafts(ctx context.Context, in *recentInput) (*output[ReviewDraftPage], error) {
	codec, pos, err := a.recent(ctx, "review-drafts", in.Cursor)
	if err != nil {
		return nil, err
	}
	items, err := reviewService(ctx, a.Queries()).Drafts(ctx, pos, in.Limit+1)
	if err != nil {
		return nil, contentError(err)
	}
	page := ReviewDraftPage{Items: items}
	if len(items) > int(in.Limit) {
		page.Items = items[:in.Limit]
		last := page.Items[in.Limit-1]
		page.NextCursor, err = codec.Encode(recentPosition{pgtype.Timestamptz{Time: last.UpdatedAt, Valid: true}, last.ID})
	}
	return contentOutput(page, err)
}
