package reviews

import (
	"context"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

// Keep identity and capability lookups local to one transaction. Never put
// the provider's private bindings or a viewer-independent snapshot in a DTO.
type teacherProjection struct {
	api     *appcore.API
	tx      pgx.Tx
	people  map[[2]string]appcore.VerifiedTeacherInfo
	replies map[[3]string]replyIdentity
}

type replyIdentity struct {
	teacher string
	allowed bool
}

func (a *routes) service(ctx context.Context, tx pgx.Tx) Service {
	s := reviewService(ctx, sqlc.New(tx))
	s.projection = &teacherProjection{api: a.API, tx: tx, people: make(map[[2]string]appcore.VerifiedTeacherInfo), replies: make(map[[3]string]replyIdentity)}
	return s
}

func (p *teacherProjection) lookup(ctx context.Context, uid, sid string) (appcore.VerifiedTeacherInfo, error) {
	key := [2]string{uid, sid}
	if info, ok := p.people[key]; ok {
		return info, nil
	}
	info, err := p.api.VerifiedTeacher(ctx, p.tx, uid, sid)
	if err != nil {
		return info, err
	}
	if !info.Verified {
		info = appcore.VerifiedTeacherInfo{}
	}
	p.people[key] = info
	return info, nil
}

func (p *teacherProjection) identity(ctx context.Context, s Service, r Review) (replyIdentity, error) {
	key := [3]string{r.TargetKind, r.TargetID, r.TermID}
	if value, ok := p.replies[key]; ok {
		return value, nil
	}
	var id replyIdentity
	info, err := p.lookup(ctx, s.UID, r.SchoolID)
	if err != nil {
		return id, err
	}
	if info.Verified && len(info.TeacherIDs) > 0 {
		teachers := []string{r.TargetID}
		if r.TargetKind == "course" {
			rows, err := s.Q.CourseReviewOptions(ctx, sqlc.CourseReviewOptionsParams{Sid: r.SchoolID, Course: r.TargetID, Term: r.TermID})
			if err != nil {
				return id, err
			}
			teachers = nil
			if len(rows) == 1 {
				teachers = rows[0].Teachers
			}
		}
		for _, teacher := range teachers {
			if slices.Contains(info.TeacherIDs, teacher) {
				id.teacher = teacher
				allowed, err := p.api.CanTeacherReply(ctx, p.tx, s.UID, r.SchoolID, teachers)
				if err != nil {
					return id, err
				}
				id.allowed = allowed && strings.TrimSpace(info.DisplayName) != ""
				break
			}
		}
	}
	p.replies[key] = id
	return id, nil
}

func disclosed(info appcore.VerifiedTeacherInfo, field DisclosureField) bool {
	switch field {
	case DisclosureName:
		return info.DisplayName != ""
	case DisclosureDepartment, DisclosureOrganization:
		return info.Department != ""
	case DisclosureGender:
		return info.Gender != ""
	case DisclosureBadge:
		return info.ShowTeacherBadge
	}
	return false
}

func (s Service) checkDisclosure(ctx context.Context, sid string, c ReviewContent) error {
	if len(c.Disclosures) == 0 {
		return nil
	}
	if !c.Signed || s.projection == nil {
		return ErrForbidden
	}
	info, err := s.projection.lookup(ctx, s.UID, sid)
	if err != nil {
		return err
	}
	for _, field := range c.Disclosures {
		if !disclosed(info, field) {
			return ErrForbidden
		}
	}
	return nil
}

func (p *teacherProjection) project(ctx context.Context, s Service, r *Review, author, parentTeacherAuthor, parentTeacherID string) error {
	if s.UID != "" && r.State == "published" {
		id, err := p.identity(ctx, s, *r)
		if err != nil {
			return err
		}
		r.CanTeacherReply = id.allowed
	}
	if r.ParentAuthor != nil && parentTeacherAuthor != "" && parentTeacherID != "" {
		parentInfo, err := p.lookup(ctx, parentTeacherAuthor, r.SchoolID)
		if err != nil {
			return err
		}
		if slices.Contains(parentInfo.TeacherIDs, parentTeacherID) {
			r.ParentAuthor.DisplayName = parentInfo.DisplayName
		}
	}
	if author == "" || r.Author == nil {
		r.Disclosures = []DisclosureField{}
		r.TeacherID = ""
		return nil
	}
	info, err := p.lookup(ctx, author, r.SchoolID)
	if err != nil {
		return err
	}
	if r.TeacherReply && !slices.Contains(info.TeacherIDs, r.TeacherID) {
		info = appcore.VerifiedTeacherInfo{}
	}
	selected := r.Disclosures
	show := func(field DisclosureField) bool {
		return r.TeacherReply || len(selected) == 0 || slices.Contains(selected, field)
	}
	if show(DisclosureName) {
		r.TeacherName = info.DisplayName
	}
	if show(DisclosureDepartment) || show(DisclosureOrganization) {
		r.TeacherDepartment = info.Department
	}
	if show(DisclosureGender) {
		r.TeacherGender = info.Gender
	}
	r.ShowTeacherBadge = show(DisclosureBadge) && info.ShowTeacherBadge
	if r.TeacherReply {
		r.Author.DisplayName = r.TeacherName
		if r.TeacherName == "" {
			r.TeacherID = ""
		}
	}
	r.Disclosures = slices.DeleteFunc(selected, func(field DisclosureField) bool { return !disclosed(info, field) })
	return nil
}

func disclosureStrings(fields []DisclosureField) []string {
	out := make([]string, len(fields))
	for i, v := range fields {
		out[i] = string(v)
	}
	return out
}
