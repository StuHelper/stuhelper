package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type TeacherHomepageRequestPayload struct {
	Kind     string              `json:"kind" enum:"hide,correction,supplement"`
	Rules    []HomepageFieldRule `json:"rules,omitempty" maxItems:"256"`
	HasPhoto bool                `json:"has_photo,omitempty"`
	Note     string              `json:"note,omitempty" maxLength:"1000"`
}

func (*Extension) Module() string { return "teacher_homepage" }

func (*Extension) ContentKinds() []string {
	return []string{"teacher_homepage_request", "teacher_homepage_complaint"}
}

func (e *Extension) KindSpecs() []moderation.KindSpec {
	return []moderation.KindSpec{
		{
			Kind:         "teacher_homepage_request",
			Module:       e.Module(),
			Actions:      []string{"approve", "reject"},
			BatchActions: []string{},
			QuickApprove: "approve",
			QuickReject:  "reject",
			ProposalMode: "replace",
		},
		{
			Kind:         "teacher_homepage_complaint",
			Module:       e.Module(),
			Actions:      []string{"approve", "reject", "hide"},
			BatchActions: []string{"reject", "hide"},
			QuickApprove: "reject",
			QuickReject:  "hide",
			QuickHide:    "hide",
			ProposalMode: "none",
		},
	}
}

func (*Extension) LockTargets(ctx context.Context, tx pgx.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	q := sqlc.New(tx)
	if err := q.ShareHomepageSchools(ctx, ids); err != nil {
		return err
	}
	if err := q.LockTeachersForHomepageModeration(ctx, ids); err != nil {
		return err
	}
	return q.LockHomepageControlsForModeration(ctx, ids)
}

func (e *Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	q := sqlc.New(tx)
	target, err := q.GetTeacherHomepageModerationTarget(ctx, t.TargetID)
	if err != nil {
		return moderation.Preview{}, appcore.ResourceError(err)
	}
	ctrl, err := loadTeacherControls(ctx, q, target.SchoolID, target.TeacherID)
	if err != nil {
		return moderation.Preview{}, err
	}
	p := moderation.Preview{
		Title:     target.Name,
		ShortCode: target.ShortCode,
		State:     ctrl.PageVisibility,
	}
	switch t.ContentKind {
	case "teacher_homepage_request":
		var payload TeacherHomepageRequestPayload
		if len(t.Payload) > 0 {
			_ = json.Unmarshal(t.Payload, &payload)
		}
		origJSON, _ := json.Marshal(ctrl.Rules)
		propJSON, _ := json.Marshal(payload.Rules)
		p.OriginalBody = string(origJSON)
		p.ProposedBody = string(propJSON)
		p.Body = payload.Note
		if p.Body == "" {
			p.Body = t.Reason
		}
		p.Fields = []moderation.Field{
			{Key: "request_kind", Value: payload.Kind},
			{Key: "page_visibility", Value: ctrl.PageVisibility},
			{Key: "reason", Value: t.Reason},
		}
		ra, raErr := q.GetTeacherHomepageRequestAsset(ctx, t.ID)
		if raErr != nil && !errors.Is(raErr, pgx.ErrNoRows) {
			return moderation.Preview{}, raErr
		}
		if raErr == nil {
			excluded, err := q.TeacherPhotoExcluded(ctx, sqlc.TeacherPhotoExcludedParams{Sid: target.SchoolID, Asset: ra.MediaAssetID})
			if err != nil {
				return moderation.Preview{}, err
			}
			if excluded {
				return p, nil
			}
			p.Attachments = []moderation.Attachment{{
				Filename: ra.Filename,
				MIME:     ra.MimeType,
				Size:     ra.SizeBytes,
				URL:      "/api/v1/admin/teacher-homepage/requests/" + t.ID + "/photo",
			}}
		}
	case "teacher_homepage_complaint":
		p.Body = t.Reason
		p.Fields = []moderation.Field{
			{Key: "page_visibility", Value: ctrl.PageVisibility},
			{Key: "category", Value: t.Category},
		}
		al, err := loadSchoolAllowlist(ctx, q, target.SchoolID)
		if err != nil {
			return p, err
		}
		var sourceDigest string
		if prof, perr := q.GetEffectiveTeacherHomepageProfile(ctx, sqlc.GetEffectiveTeacherHomepageProfileParams{
			SchoolID:  target.SchoolID,
			TeacherID: target.TeacherID,
		}); perr == nil {
			sourceDigest = prof.SourceDigest
		} else if !errors.Is(perr, pgx.ErrNoRows) {
			return p, perr
		}
		if homepageDisplayRevision(sourceDigest, ctrl.Revision, al.Revision) != t.TargetRevision {
			p.Fields = append(p.Fields, moderation.Field{Key: "page_changed", Value: "true"})
		}
	}
	return p, nil
}

func mergeHomepageRules(existing, incoming []HomepageFieldRule) ([]HomepageFieldRule, error) {
	out := slices.Clone(existing)
	indexByKey := make(map[HomepageFieldSelector]int, len(out))
	for i, r := range out {
		indexByKey[HomepageFieldSelector{Field: r.Field.Field, Label: normalizeHomepageLabelKey(r.Field.Label)}] = i
	}
	for _, r := range incoming {
		k := HomepageFieldSelector{Field: r.Field.Field, Label: normalizeHomepageLabelKey(r.Field.Label)}
		if idx, exists := indexByKey[k]; exists {
			out[idx] = r
		} else {
			indexByKey[k] = len(out)
			out = append(out, r)
		}
	}
	if len(out) > 256 {
		return nil, appcore.Conflict()
	}
	return out, nil
}

func (e *Extension) ApplyDecision(ctx context.Context, tx pgx.Tx, task moderation.Task, d moderation.Decision) (int32, string, error) {
	q := sqlc.New(tx)
	target, err := q.GetTeacherHomepageModerationTarget(ctx, task.TargetID)
	if err != nil {
		return 0, "", appcore.ResourceError(err)
	}
	if target.School != task.School || target.Campus != task.Campus {
		return 0, "", appcore.Forbidden()
	}
	if target.Status != "active" {
		return 0, "", appcore.Conflict()
	}
	ctrl, err := loadTeacherControls(ctx, q, target.SchoolID, target.TeacherID)
	if err != nil {
		return 0, "", err
	}
	actorID := appcore.Current(ctx).ID

	switch task.ContentKind {
	case "teacher_homepage_request":
		var payload TeacherHomepageRequestPayload
		if len(task.Payload) > 0 {
			if err := json.Unmarshal(task.Payload, &payload); err != nil {
				return 0, "", appcore.Invalid()
			}
		}
		reporterID, err := q.NotificationReporter(ctx, task.ID)
		if err != nil {
			return 0, "", err
		}
		switch d.Action {
		case "approve":
			if payload.Kind != "hide" {
				if e.api == nil {
					return 0, "", appcore.Forbidden()
				}
				info, verr := e.api.VerifiedTeacher(ctx, tx, reporterID, target.SchoolID)
				if verr != nil {
					return 0, "", verr
				}
				if !info.Verified || !slices.Contains(info.TeacherIDs, target.TeacherID) {
					return 0, "", appcore.Conflict()
				}
			}
			nextVis := ctrl.PageVisibility
			nextIndep := ctrl.Independent
			nextRules := ctrl.Rules
			nextPhotoID := ctrl.OverridePhotoAssetID
			var nextPhotoW, nextPhotoH pgtype.Int4
			if nextPhotoID != "" {
				nextPhotoW = pgtype.Int4{Int32: ctrl.OverridePhotoWidth, Valid: true}
				nextPhotoH = pgtype.Int4{Int32: ctrl.OverridePhotoHeight, Valid: true}
			}
			switch payload.Kind {
			case "hide":
				if nextVis == "visible" {
					nextVis = "hidden"
				}
			case "correction", "supplement":
				if len(payload.Rules) > 0 {
					norm, nerr := normalizeFieldRules(payload.Rules)
					if nerr != nil {
						return 0, "", appcore.Invalid()
					}
					nextRules, nerr = mergeHomepageRules(nextRules, norm)
					if nerr != nil {
						return 0, "", nerr
					}
				}
				if payload.Kind == "supplement" {
					nextIndep = true
				}
				ra, raErr := q.GetTeacherHomepageRequestAsset(ctx, task.ID)
				if raErr == nil {
					excluded, err := q.TeacherPhotoExcluded(ctx, sqlc.TeacherPhotoExcludedParams{Sid: target.SchoolID, Asset: ra.MediaAssetID})
					if err != nil {
						return 0, "", err
					}
					if excluded {
						return 0, "", appcore.Conflict()
					}
					nextPhotoID = ra.MediaAssetID
					nextPhotoW = pgtype.Int4{Int32: ra.Width, Valid: true}
					nextPhotoH = pgtype.Int4{Int32: ra.Height, Valid: true}
					if payload.Kind == "supplement" {
						nextIndep = true
					}
					if err := q.ActivateTeacherHomepageImageAsset(ctx, sqlc.ActivateTeacherHomepageImageAssetParams{
						TargetID: target.TeacherID,
						ID:       ra.MediaAssetID,
					}); err != nil {
						return 0, "", err
					}
					if err := q.DeleteTeacherHomepageRequestAsset(ctx, task.ID); err != nil {
						return 0, "", err
					}
				} else if !errors.Is(raErr, pgx.ErrNoRows) {
					return 0, "", raErr
				} else if payload.HasPhoto {
					return 0, "", appcore.Conflict()
				}
			default:
				return 0, "", appcore.Invalid()
			}
			rulesJSON, err := json.Marshal(nextRules)
			if err != nil {
				return 0, "", err
			}
			saved, err := q.UpsertTeacherHomepageControls(ctx, sqlc.UpsertTeacherHomepageControlsParams{
				SchoolID:             target.SchoolID,
				TeacherID:            target.TeacherID,
				PageVisibility:       nextVis,
				Independent:          nextIndep,
				Rules:                rulesJSON,
				OverridePhotoAssetID: nextPhotoID,
				OverridePhotoWidth:   nextPhotoW,
				OverridePhotoHeight:  nextPhotoH,
				ActorID:              actorID,
			})
			if err != nil {
				return 0, "", err
			}
			if err := attachment.Release(ctx, tx, "", "teacher_homepage", target.TeacherID, task.ID); err != nil {
				return 0, "", err
			}
			if e.api != nil && reporterID != "" {
				if err := e.api.NotifyTx(ctx, tx, appcore.NotificationEvent{
					OwnerID:      reporterID,
					ActorID:      actorID,
					SourceModule: e.Module(),
					TargetKind:   "teacher_homepage",
					TargetID:     target.TeacherID,
					TitleKey:     "teacher_homepage.request_approved",
					ReasonCode:   moderation.CategoryCode(d.Category),
					DedupKey:     fmt.Sprintf("thp_req:%s:approved", task.ID),
				}); err != nil {
					return 0, "", err
				}
			}
			return saved.Revision, saved.PageVisibility, nil

		case "reject":
			if err := q.DeleteTeacherHomepageRequestAsset(ctx, task.ID); err != nil {
				return 0, "", err
			}
			if err := attachment.Release(ctx, tx, "", "teacher_homepage", task.ID); err != nil {
				return 0, "", err
			}
			if e.api != nil && reporterID != "" {
				if err := e.api.NotifyTx(ctx, tx, appcore.NotificationEvent{
					OwnerID:      reporterID,
					ActorID:      actorID,
					SourceModule: e.Module(),
					TargetKind:   "teacher_homepage",
					TargetID:     target.TeacherID,
					TitleKey:     "teacher_homepage.request_rejected",
					ReasonCode:   moderation.CategoryCode(d.Category),
					DedupKey:     fmt.Sprintf("thp_req:%s:rejected", task.ID),
				}); err != nil {
					return 0, "", err
				}
			}
			rev := ctrl.Revision
			if rev < 1 {
				rev = 1
			}
			return rev, ctrl.PageVisibility, nil
		default:
			return 0, "", appcore.Invalid()
		}

	case "teacher_homepage_complaint":
		rev := ctrl.Revision
		if rev < 1 {
			rev = 1
		}
		state := ctrl.PageVisibility
		switch d.Action {
		case "approve", "hide":
			if ctrl.PageVisibility == "visible" {
				rulesJSON, err := json.Marshal(ctrl.Rules)
				if err != nil {
					return 0, "", err
				}
				var pw, ph pgtype.Int4
				if ctrl.OverridePhotoAssetID != "" {
					pw = pgtype.Int4{Int32: ctrl.OverridePhotoWidth, Valid: true}
					ph = pgtype.Int4{Int32: ctrl.OverridePhotoHeight, Valid: true}
				}
				saved, err := q.UpsertTeacherHomepageControls(ctx, sqlc.UpsertTeacherHomepageControlsParams{
					SchoolID:             target.SchoolID,
					TeacherID:            target.TeacherID,
					PageVisibility:       "hidden",
					Independent:          ctrl.Independent,
					Rules:                rulesJSON,
					OverridePhotoAssetID: ctrl.OverridePhotoAssetID,
					OverridePhotoWidth:   pw,
					OverridePhotoHeight:  ph,
					ActorID:              actorID,
				})
				if err != nil {
					return 0, "", err
				}
				rev = saved.Revision
				state = saved.PageVisibility
			}
		case "reject":
			// No visibility change on dismissal.
		default:
			return 0, "", appcore.Invalid()
		}
		if e.api != nil {
			if err := e.api.NotifyDecision(ctx, tx, appcore.DecisionNotice{
				Task:       task,
				Decision:   d,
				OwnerID:    "",
				TargetKind: "teacher_homepage",
				Revision:   rev,
			}); err != nil {
				return 0, "", err
			}
		}
		return rev, state, nil
	default:
		return 0, "", appcore.Invalid()
	}
}

// OverviewProvider implementation for pending teacher homepage matches.
func (*Extension) OverviewCards(ctx context.Context, tx pgx.Tx, actor appcore.Session, school string) ([]appcore.OverviewCard, *time.Time, error) {
	allSchools := false
	var schools []string
	wantSchool := appcore.Dimension(school)
	for _, g := range actor.Grants {
		target := school
		if target == "" {
			target = g.School
		}
		if g.Permission != teacherHomepageRead || !appcore.Covers(g.Scope, teacherHomepageScope(target)) {
			continue
		}
		if school != "" {
			if g.School == "*" || g.School == wantSchool {
				schools = []string{school}
				allSchools = false
				break
			}
			continue
		}
		if g.School == "*" {
			allSchools = true
			schools = nil
			break
		}
		if !slices.Contains(schools, g.School) {
			schools = append(schools, g.School)
		}
	}
	if !allSchools && len(schools) == 0 {
		return nil, nil, nil
	}
	row, err := sqlc.New(tx).CountPendingTeacherHomepageMatches(ctx, sqlc.CountPendingTeacherHomepageMatchesParams{
		AllSchools: allSchools,
		Schools:    schools,
	})
	if err != nil {
		return nil, nil, err
	}
	var oldest *time.Time
	if row.PendingCount > 0 {
		if ts, ok := row.OldestPendingAt.(time.Time); ok && !ts.IsZero() {
			oldest = &ts
		}
	}
	card := appcore.OverviewCard{
		Key:       "teacher_homepage.pending_matches",
		Count:     row.PendingCount,
		RoutePath: "/teacher-homepage/matching",
		Danger:    false,
	}
	return []appcore.OverviewCard{card}, oldest, nil
}

// MoveCatalog keeps waiting teacher_homepage moderation tasks synced when a teacher changes campus.
func (*Extension) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	if p.Kind != "teacher" || p.Source != p.Target {
		return nil
	}
	q := sqlc.New(tx)
	if err := q.LockHomepageControlsForModeration(ctx, []string{p.Source}); err != nil {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.MoveTeacherHomepageTasksCampus(ctx, sqlc.MoveTeacherHomepageTasksCampusParams{
			Sid:    p.Sid,
			Target: p.Target,
			Campus: p.Campus,
		})
	})
}

// CloseAccount removes user enrollments, recent courses, and closes pending teacher homepage requests.
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	if err := q.DeleteEnrollmentSnapshots(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteUserEnrollments(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteUserRecentCourses(ctx, uid); err != nil {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		taskIDs, err := q.CloseUserHomepageRequests(ctx, uid)
		if err != nil || len(taskIDs) == 0 {
			return err
		}
		return attachment.Release(ctx, tx, uid, "teacher_homepage", taskIDs...)
	})
}

func teacherHomepageModerationSearch(teacherName, shortCode, extra string) string {
	return strings.TrimSpace(shortCode + " " + teacherName + " " + extra)
}
