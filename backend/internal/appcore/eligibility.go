package appcore

import (
	"context"
	"regexp"

	"github.com/jackc/pgx/v5"
)

var eligibilityActionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

type eligibilityKey struct{}
type routeEligibility struct {
	operation, action, school string
	guard                     GuardClass
}

// CheckEligibilityScope rechecks the declared action using a database-resolved
// school, including the school guard without spending the request budget twice.
func (a *API) CheckEligibilityScope(ctx context.Context, school string) *Problem {
	gate, ok := ctx.Value(eligibilityKey{}).(routeEligibility)
	if !ok || !ValidSchoolSlug(school) || (gate.school != "" && gate.school != school) {
		return Forbidden()
	}
	if gate.guard == Protected && gate.school == "" {
		if p := a.CheckGuardScope(ctx, gate.operation, school); p != nil {
			return p
		}
	}
	return a.CheckEligibility(ctx, EligibilityInput{Action: gate.action, Principal: Current(ctx), Operation: gate.operation, School: school})
}

func (a *API) CanTeacherReply(ctx context.Context, tx pgx.Tx, userID, schoolID string, teacherIDs []string) (bool, error) {
	if a.teacherReplyProvider == nil {
		return false, nil
	}
	return a.teacherReplyProvider.CanTeacherReply(ctx, tx, userID, schoolID, teacherIDs)
}

func (a *API) PublicProfileFacts(ctx context.Context, tx pgx.Tx, userID, schoolSlug string) (PublicProfileFacts, error) {
	if a.profileFactsProvider == nil || !ValidSchoolSlug(schoolSlug) {
		return PublicProfileFacts{}, nil
	}
	return a.profileFactsProvider.PublicProfileFacts(ctx, tx, userID, schoolSlug)
}

func (a *API) ReadFeedbackAttachment(ctx context.Context, tx pgx.Tx, ticketID, attachmentID string) ([]byte, error) {
	if a.attachmentReader == nil {
		return nil, NotFound()
	}
	return a.attachmentReader.ReadFeedbackAttachment(ctx, tx, ticketID, attachmentID)
}
