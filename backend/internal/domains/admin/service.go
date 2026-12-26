package admin

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

var validScopeDimensionRe = regexp.MustCompile(`^(\*|[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})$`)

func ValidScopeDimension(v string) bool {
	return validScopeDimensionRe.MatchString(v)
}

func (s Scope) Valid() bool {
	return ValidScopeDimension(s.School) &&
		ValidScopeDimension(s.Campus) &&
		ValidScopeDimension(s.Module) &&
		ValidScopeDimension(s.GroupID)
}

type Scope struct {
	School  string `json:"school,omitempty" default:"*" minLength:"1" maxLength:"100" pattern:"^(\\*|[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})$"`
	Campus  string `json:"campus,omitempty" default:"*" minLength:"1" maxLength:"100" pattern:"^(\\*|[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})$"`
	Module  string `json:"module,omitempty" default:"*" minLength:"1" maxLength:"100" pattern:"^(\\*|[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})$"`
	GroupID string `json:"group_id,omitempty" default:"*" minLength:"1" maxLength:"100" pattern:"^(\\*|[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})$"`
}

// AuditFilter uses inclusive from and exclusive until. Normalize before signing
// so equivalent offsets and UUID casing describe the same result set.
type AuditFilter struct {
	Actor      string    `query:"actor" format:"uuid"`
	Action     string    `query:"action" maxLength:"160"`
	TargetType string    `query:"target_type" maxLength:"160"`
	TargetID   string    `query:"target_id" maxLength:"512"`
	From       time.Time `query:"from" doc:"Inclusive start (RFC3339)"`
	Until      time.Time `query:"until" doc:"Exclusive end (RFC3339)"`
}

func (f *AuditFilter) Normalize() bool {
	f.Actor = strings.ToLower(f.Actor)
	f.Action = strings.TrimSpace(f.Action)
	f.TargetType = strings.TrimSpace(f.TargetType)
	f.TargetID = strings.TrimSpace(f.TargetID)
	f.From, f.Until = f.From.UTC(), f.Until.UTC()
	return f.From.IsZero() || f.Until.IsZero() || f.From.Before(f.Until)
}

type Position struct {
	Time time.Time
	ID   string
}

type AuditEntry struct {
	ID         string `json:"id"`
	Actor      string `json:"actor_id"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	Target     string `json:"target_id"`
	Before     any    `json:"before_value"`
	After      any    `json:"after_value"`
	Reason     string `json:"reason"`
	Scope
	At time.Time `json:"created_at"`
}

type Page struct {
	Items  []AuditEntry `json:"items"`
	Cursor string       `json:"cursor"`
}

type Service struct{ Q *sqlc.Queries }

func (s Service) Audit(ctx context.Context, pos *Position, scope Scope, filter AuditFilter) (Page, *Position, error) {
	const size = 20
	args := sqlc.AuditParams{Limit: size + 1, School: scope.School, Campus: scope.Campus, Module: scope.Module, GroupID: scope.GroupID,
		Actor: filter.Actor, Action: filter.Action, TargetType: filter.TargetType, TargetID: filter.TargetID,
		FromTime:  pgtype.Timestamptz{Time: filter.From, Valid: !filter.From.IsZero()},
		UntilTime: pgtype.Timestamptz{Time: filter.Until, Valid: !filter.Until.IsZero()}}
	if pos != nil {
		args.CursorTime = pgtype.Timestamptz{Time: pos.Time, Valid: true}
		if err := args.LastID.Scan(pos.ID); err != nil {
			return Page{}, nil, err
		}
	}
	rows, err := s.Q.Audit(ctx, args)
	if err != nil {
		return Page{}, nil, err
	}
	page := Page{Items: []AuditEntry{}}
	for i, r := range rows {
		if i == size {
			last := page.Items[i-1]
			return page, &Position{last.At, last.ID}, nil
		}
		e := AuditEntry{
			ID:         r.ID.String(),
			Actor:      r.ActorID.String(),
			Action:     r.Action,
			TargetType: r.TargetType,
			Target:     r.TargetID,
			Reason:     r.Reason,
			Scope:      Scope{School: r.School, Campus: r.Campus, Module: r.Module, GroupID: r.GroupID},
			At:         r.CreatedAt.Time,
		}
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
