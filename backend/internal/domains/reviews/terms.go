package reviews

import (
	"context"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
)

func (t Term) valid() bool {
	_, a := time.Parse(time.DateOnly, t.StartsOn)
	_, b := time.Parse(time.DateOnly, t.EndsOn)
	return a == nil && b == nil && t.StartsOn <= t.EndsOn && strings.TrimSpace(t.Code) != "" && strings.TrimSpace(t.Name) != ""
}
func (s Service) CreateTerm(ctx context.Context, school string, t Term) (Term, error) {
	if !t.valid() {
		return Term{}, ErrInvalid
	}
	return decode[Term](s.Q.CreateTerm(ctx, sqlc.CreateTermParams{School: school, Name: t.Name, Code: t.Code, Starts: t.StartsOn, Ends: t.EndsOn, Status: t.Status}))
}
func (s Service) LockTerm(ctx context.Context, school, id string) (Term, error) {
	return decode[Term](s.Q.LockTerm(ctx, sqlc.LockTermParams{School: school, ID: id}))
}
func (s Service) UpdateTerm(ctx context.Context, t Term) (Term, error) {
	if !t.valid() {
		return Term{}, ErrInvalid
	}
	return decode[Term](s.Q.UpdateTerm(ctx, sqlc.UpdateTermParams{ID: t.ID, Name: t.Name, Code: t.Code, Starts: t.StartsOn, Ends: t.EndsOn, Status: t.Status}))
}
