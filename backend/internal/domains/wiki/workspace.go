package wiki

import (
	"context"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type WikiWork struct {
	ShortCode     string    `json:"short_code"`
	Title         string    `json:"title"`
	Updated       time.Time `json:"updated_at"`
	DraftRevision int32     `json:"draft_revision,omitempty"`
	Draft         string    `json:"draft_id,omitempty" format:"uuid"`
	Submission    string    `json:"submission_id,omitempty" format:"uuid"`
	Decision      string    `json:"decision_action"`
}
type WikiWorkspace struct {
	Mode  string     `json:"edit_mode" enum:"read_only,review_required,trusted_publish"`
	Items []WikiWork `json:"items" nullable:"false"`
}

func (r routes) workspace(ctx context.Context, in *SchoolPath) (*output[WikiWorkspace], error) {
	var out WikiWorkspace
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		out.Mode, err = editMode(ctx, q, in.School)
		if err != nil {
			return err
		}
		out.Items, err = app.DecodeRows[WikiWork](q.WikiMyWork(ctx, sqlc.WikiMyWorkParams{School: in.School, Uid: app.Current(ctx).ID}))
		return err
	})
	return reply(out, err)
}

// Structural administrators do not receive moderation history or content.
type WikiPlacement struct {
	WikiLocation
	WikiImpact
	ID       string `json:"id" format:"uuid"`
	State    string `json:"state"`
	Revision int32  `json:"revision"`
	Sort     int32  `json:"sort_order"`
}

func (r routes) placement(ctx context.Context, in *PagePath) (*output[WikiPlacement], error) {
	var out WikiPlacement
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		s, err := app.SessionGrantsInTx(ctx, tx)
		if err != nil {
			return err
		}
		if !s.Allows(manage, app.ModuleScope(in.School, "", "wiki")) {
			return app.Forbidden()
		}
		q := sqlc.New(tx)
		p, err := q.WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: in.School, Code: in.Code})
		if err != nil {
			return err
		}
		impact, err := q.WikiDescendants(ctx, p.ID)
		out = WikiPlacement{WikiLocation: WikiLocation{Section: p.SectionID, Campus: p.CampusID, Parent: p.ParentID}, WikiImpact: WikiImpact(impact), ID: p.ID, State: p.State, Revision: p.Revision, Sort: p.SortOrder}
		return err
	})
	return reply(out, err)
}
