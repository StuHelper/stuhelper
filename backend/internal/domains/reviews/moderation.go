package reviews

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

type Handler struct{}

func (Handler) Module() string { return "reviews" }
func (Handler) ContentKinds() []string {
	return []string{"review", "review_reply", "review_append", "review_report", "review_edit_request", "review_delete_request", "review_appeal"}
}

func (Handler) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	var p moderation.Preview
	r, err := (Service{Q: sqlc.New(tx)}).One(ctx, "admin", t.TargetID, "")
	if err != nil {
		return p, err
	}
	if t.School != r.School || t.Campus != r.Campus {
		return p, ErrForbidden
	}
	p = moderation.Preview{Title: r.Title, Body: r.Body, State: r.State, ShortCode: r.ShortCode}
	var request proposal
	if err = json.Unmarshal(t.Payload, &request); err != nil {
		return p, err
	}
	if t.ContentKind == "review_append" {
		for _, a := range r.Appends {
			if a.ID == request.AppendID {
				p.Body = a.Body
				p.State = a.State
				return p, nil
			}
		}
		return p, pgx.ErrNoRows
	}
	p.ProposedBody = request.Body
	return p, nil
}

func (Handler) ApplyDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision) error {
	w := Writer{Tx: tx, Service: Service{Q: sqlc.New(tx)}}
	r, err := w.Lock(ctx, t.TargetID, "", true)
	if err != nil {
		return err
	}
	if t.School != r.School || t.Campus != r.Campus {
		return ErrForbidden
	}
	var request proposal
	if err = json.Unmarshal(t.Payload, &request); err != nil {
		return err
	}
	if t.ContentKind == "review_append" {
		state := "removed"
		switch d.Action {
		case "approve":
			state = "published"
		case "remove", "reject", "hide":
		default:
			return ErrInvalid
		}
		n, e := w.Q.DecideAppend(ctx, sqlc.DecideAppendParams{ID: request.AppendID, Review: r.ID, State: state})
		if e == nil && n != 1 {
			return ErrConflict
		}
		return e
	}
	if t.TargetRevision != r.Revision {
		return ErrConflict
	}
	old := r.State
	if old == "withdrawn" {
		return ErrConflict
	}
	switch d.Action {
	case "approve":
		switch t.ContentKind {
		case "review_delete_request":
			r.State = "removed"
		case "review_edit_request":
			if strings.TrimSpace(request.Body) == "" {
				return ErrInvalid
			}
			r.Body = request.Body
		case "review_report":
			r.State = "hidden"
		default:
			r.State = "published"
		}
	case "reject":
		if t.ContentKind != "review" && t.ContentKind != "review_reply" {
			return nil
		}
		r.State = "removed"
	case "hide":
		r.State = "hidden"
	case "remove":
		r.State = "removed"
	case "restore":
		r.State = "published"
	case "feature", "unfeature":
		if old != "published" || t.ContentKind != "review" {
			return ErrInvalid
		}
		r.Featured = d.Action == "feature"
	default:
		return ErrInvalid
	}
	r.ReasonCode = d.Category
	if r.ReasonCode == "" && r.State != "published" {
		r.ReasonCode = t.Category
	}
	return w.save(ctx, r, old, t.ID)
}
