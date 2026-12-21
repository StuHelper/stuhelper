package catalog

import (
	"context"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
)

type termWriter struct{ Q *sqlc.Queries }

func validTerm(t academic.Term) bool {
	_, a := time.Parse(time.DateOnly, t.StartsOn)
	_, b := time.Parse(time.DateOnly, t.EndsOn)
	return a == nil && b == nil && t.StartsOn <= t.EndsOn && strings.TrimSpace(t.Code) != "" && strings.TrimSpace(t.Name) != ""
}
func (s termWriter) CreateTerm(ctx context.Context, school string, t academic.Term) (academic.Term, error) {
	if !validTerm(t) {
		return academic.Term{}, ErrInvalid
	}
	return decode[academic.Term](s.Q.CreateTerm(ctx, sqlc.CreateTermParams{School: school, Name: t.Name, Code: t.Code, Starts: t.StartsOn, Ends: t.EndsOn, Status: t.Status}))
}
func (s termWriter) LockTerm(ctx context.Context, school, id string) (academic.Term, error) {
	return decode[academic.Term](s.Q.LockTerm(ctx, sqlc.LockTermParams{School: school, ID: id}))
}
func (s termWriter) UpdateTerm(ctx context.Context, t academic.Term) (academic.Term, error) {
	if !validTerm(t) {
		return academic.Term{}, ErrInvalid
	}
	return decode[academic.Term](s.Q.UpdateTerm(ctx, sqlc.UpdateTermParams{ID: t.ID, Name: t.Name, Code: t.Code, Starts: t.StartsOn, Ends: t.EndsOn, Status: t.Status}))
}
