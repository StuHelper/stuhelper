package admin

import (
	"context"
	"encoding/json"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type Position struct {
	Time time.Time
	ID   string
}

type AuditEntry struct {
	ID     string    `json:"id"`
	Actor  string    `json:"actor_id"`
	Action string    `json:"action"`
	Target string    `json:"target_id"`
	Before any       `json:"before_value"`
	After  any       `json:"after_value"`
	Reason string    `json:"reason"`
	At     time.Time `json:"created_at"`
}

type Page struct {
	Items  []AuditEntry `json:"items"`
	Cursor string       `json:"cursor"`
}

type Service struct{ Q *sqlc.Queries }

func (s Service) Audit(ctx context.Context, pos *Position) (Page, *Position, error) {
	const size = 20
	var rows []sqlc.PlatformAuditLog
	var err error
	if pos == nil {
		rows, err = s.Q.AuditFirst(ctx, size+1)
	} else {
		args := sqlc.AuditAfterParams{Limit: size + 1, Until: pgtype.Timestamptz{Time: pos.Time, Valid: true}}
		if err = args.LastID.Scan(pos.ID); err != nil {
			return Page{}, nil, err
		}
		rows, err = s.Q.AuditAfter(ctx, args)
	}
	if err != nil {
		return Page{}, nil, err
	}
	page := Page{Items: []AuditEntry{}}
	for i, r := range rows {
		if i == size {
			last := page.Items[i-1]
			return page, &Position{last.At, last.ID}, nil
		}
		e := AuditEntry{ID: r.ID.String(), Actor: r.ActorID.String(), Action: r.Action, Target: r.TargetID, Reason: r.Reason, At: r.CreatedAt.Time}
		if r.BeforeValue != nil {
			if err = json.Unmarshal(r.BeforeValue, &e.Before); err != nil {
				return Page{}, nil, err
			}
		}
		if err = json.Unmarshal(r.AfterValue, &e.After); err != nil {
			return Page{}, nil, err
		}
		page.Items = append(page.Items, e)
	}
	return page, nil, nil
}
