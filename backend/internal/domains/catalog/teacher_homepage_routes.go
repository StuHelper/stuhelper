package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
)

const (
	teacherHomepageRead    = "teacher_homepage.read"
	teacherHomepageManage  = "teacher_homepage.manage"
	teacherHomepageRefresh = "teacher_homepage.refresh"
)

func teacherHomepageScope(school string) appcore.Scope {
	return appcore.Scope{School: appcore.Dimension(school), Campus: "*", Module: "teacher_homepage", GroupID: "*"}
}

type TeacherHomepageSchoolInput struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

func (in TeacherHomepageSchoolInput) AuthorizationScope() appcore.Scope {
	return teacherHomepageScope(in.School)
}

type TeacherHomepageSite struct {
	ID                    string    `json:"id" format:"uuid"`
	SchoolID              string    `json:"school_id" format:"uuid"`
	Code                  string    `json:"code"`
	Name                  string    `json:"name"`
	BaseURL               string    `json:"base_url"`
	AdapterKey            string    `json:"adapter_key"`
	Enabled               bool      `json:"enabled"`
	ScheduleEnabled       bool      `json:"schedule_enabled"`
	ScheduleDays          []int16   `json:"schedule_days" nullable:"false"`
	ScheduleStartMinute   int32     `json:"schedule_start_minute"`
	ScheduleWindowMinutes int32     `json:"schedule_window_minutes"`
	ScheduleTimezone      string    `json:"schedule_timezone"`
	Revision              int32     `json:"revision"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type TeacherHomepageSitesResponse struct {
	Items             []TeacherHomepageSite `json:"items" nullable:"false"`
	AvailableAdapters []string              `json:"available_adapters" nullable:"false"`
}

type TeacherHomepageAllowlistResponse struct {
	SchoolID             string                  `json:"school_id" format:"uuid"`
	AllowedDomains       []string                `json:"allowed_domains" nullable:"false"`
	AllowedFields        []HomepageFieldSelector `json:"allowed_fields" nullable:"false"`
	FieldsCustomized     bool                    `json:"fields_customized"`
	ExcludedPhotoSHA256s []string                `json:"excluded_photo_sha256s" nullable:"false"`
	Revision             int32                   `json:"revision"`
	UpdatedAt            *time.Time              `json:"updated_at,omitempty"`
}

type MatchCandidate struct {
	ID         string `json:"id" format:"uuid"`
	ShortCode  string `json:"short_code"`
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"`
	Department string `json:"department,omitempty"`
}

type MatchDecisionSummary struct {
	Action           string    `json:"action" enum:"bind,reject,revoke"`
	TeacherID        *string   `json:"teacher_id,omitempty" format:"uuid"`
	TeacherName      string    `json:"teacher_name,omitempty"`
	TeacherShortCode string    `json:"teacher_short_code,omitempty"`
	Revision         int32     `json:"revision"`
	Reason           string    `json:"reason"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type TeacherHomepageMatchItem struct {
	ID             string                `json:"id" format:"uuid"`
	SiteID         string                `json:"site_id" format:"uuid"`
	SiteCode       string                `json:"site_code"`
	SiteName       string                `json:"site_name"`
	SourceKey      string                `json:"source_key"`
	SourceURL      string                `json:"source_url"`
	Name           string                `json:"name"`
	Unit           string                `json:"unit"`
	Position       string                `json:"position"`
	Discipline     string                `json:"discipline"`
	AutoTeacherID  *string               `json:"auto_teacher_id,omitempty" format:"uuid"`
	MatchReason    string                `json:"match_reason"`
	CandidateCount int32                 `json:"candidate_count"`
	Candidates     []MatchCandidate      `json:"candidates" nullable:"false"`
	Decision       *MatchDecisionSummary `json:"decision,omitempty"`
	Present        bool                  `json:"present"`
	FetchedAt      time.Time             `json:"fetched_at"`
}

type TeacherHomepageMatchesPage struct {
	Items      []TeacherHomepageMatchItem `json:"items" nullable:"false"`
	NextCursor string                     `json:"next_cursor,omitempty"`
}

type TeacherHomepageControlsState struct {
	SchoolID             string              `json:"school_id" format:"uuid"`
	TeacherID            string              `json:"teacher_id" format:"uuid"`
	PageVisibility       string              `json:"page_visibility" enum:"visible,hidden,stopped"`
	Independent          bool                `json:"independent"`
	Rules                []HomepageFieldRule `json:"rules" nullable:"false"`
	OverridePhotoAssetID string              `json:"override_photo_asset_id,omitempty"`
	OverridePhotoWidth   int32               `json:"override_photo_width,omitempty"`
	OverridePhotoHeight  int32               `json:"override_photo_height,omitempty"`
	Revision             int32               `json:"revision"`
	UpdatedAt            *time.Time          `json:"updated_at,omitempty"`
}

type TeacherHomepageControlsResponse struct {
	TeacherID        string                       `json:"teacher_id" format:"uuid"`
	TeacherShortCode string                       `json:"teacher_short_code"`
	TeacherName      string                       `json:"teacher_name"`
	Source           *TeacherHomepageProfileView  `json:"source,omitempty"`
	Controls         TeacherHomepageControlsState `json:"controls"`
}

type TeacherHomepageRefreshRun struct {
	ID             string         `json:"id" format:"uuid"`
	SchoolID       string         `json:"school_id" format:"uuid"`
	SiteID         string         `json:"site_id,omitempty"`
	RiverJobID     int64          `json:"river_job_id,omitempty"`
	Mode           string         `json:"mode" enum:"incremental,full"`
	Trigger        string         `json:"trigger" enum:"manual,scheduled"`
	Status         string         `json:"status" enum:"queued,running,succeeded,failed,timed_out"`
	RequestedBy    string         `json:"requested_by,omitempty"`
	RequestedAt    time.Time      `json:"requested_at"`
	StartedAt      *time.Time     `json:"started_at,omitempty"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
	DeadlineAt     time.Time      `json:"deadline_at"`
	DurationMs     int64          `json:"duration_ms"`
	RequestsCount  int64          `json:"requests_count"`
	SitesFetched   int32          `json:"sites_fetched"`
	MatchedCount   int32          `json:"matched_count"`
	UnmatchedCount int32          `json:"unmatched_count"`
	FailureReason  string         `json:"failure_reason,omitempty"`
	Diagnostic     map[string]any `json:"diagnostic,omitempty"`
}

type TeacherHomepageRefreshRunsResponse struct {
	Items          []TeacherHomepageRefreshRun `json:"items" nullable:"false"`
	MatchedCount   int32                       `json:"matched_count"`
	UnmatchedCount int32                       `json:"unmatched_count"`
}

type MyTeacherHomepageRequestItem struct {
	ID             string                        `json:"id" format:"uuid"`
	TicketNo       string                        `json:"ticket_no"`
	State          string                        `json:"state" enum:"waiting,decided,failed"`
	Reason         string                        `json:"reason"`
	Payload        TeacherHomepageRequestPayload `json:"payload"`
	DecisionAction string                        `json:"decision_action,omitempty"`
	DecisionReason string                        `json:"decision_reason,omitempty"`
	PhotoAssetID   string                        `json:"photo_asset_id,omitempty"`
	CreatedAt      time.Time                     `json:"created_at"`
	DecidedAt      *time.Time                    `json:"decided_at,omitempty"`
}

type TeacherHomepageSubmissionReceipt struct {
	TaskID string `json:"task_id" format:"uuid"`
}

func (e *Extension) streamAssetBlob(ctx context.Context, assetID string) (*attachment.StreamResponse, error) {
	if e.Storage == nil {
		return nil, appcore.NotFound()
	}
	row, err := e.api.Queries().GetMediaAssetBlob(ctx, assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, appcore.NotFound()
	}
	if err != nil {
		return nil, err
	}
	if !attachment.RasterImage(row.MimeType) || row.SizeBytes <= 0 || row.SizeBytes > homepageMaxBodyImageBytes {
		return nil, appcore.NotFound()
	}
	f, err := e.Storage.OpenBlob(ctx, e.api.Pool(), row.BlobID)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, appcore.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return attachment.Stream(row.Filename, row.MimeType, true, 0, row.SizeBytes, row.SizeBytes, false, func(w io.Writer) error {
		defer func() { _ = f.Close() }()
		_, err := io.CopyN(w, f, row.SizeBytes)
		return err
	}), nil
}

func (a *routes) loadRenderedTeacherHomepage(ctx context.Context, tx pgx.Tx, school, shortCode string, reveal bool) (sqlc.ResolveTeacherByShortCodeRow, loadedControls, homepageRenderResult, error) {
	q := sqlc.New(tx)
	teacher, err := q.ResolveTeacherByShortCode(ctx, sqlc.ResolveTeacherByShortCodeParams{
		School:    school,
		ShortCode: shortCode,
	})
	if err != nil {
		return teacher, loadedControls{}, homepageRenderResult{}, err
	}
	ctrl, err := loadTeacherControls(ctx, q, teacher.SchoolID, teacher.ID)
	if err != nil {
		return teacher, ctrl, homepageRenderResult{}, err
	}
	al, err := loadSchoolAllowlist(ctx, q, teacher.SchoolID)
	if err != nil {
		return teacher, ctrl, homepageRenderResult{}, err
	}
	var prof *sqlc.GetEffectiveTeacherHomepageProfileRow
	var bodyAssets []sqlc.ListTeacherHomepageBodyAssetsRow
	pRow, perr := q.GetEffectiveTeacherHomepageProfile(ctx, sqlc.GetEffectiveTeacherHomepageProfileParams{
		SchoolID:  teacher.SchoolID,
		TeacherID: teacher.ID,
	})
	if perr == nil {
		if pRow.PhotoAssetID != "" {
			excluded, err := q.TeacherPhotoExcluded(ctx, sqlc.TeacherPhotoExcludedParams{Sid: teacher.SchoolID, Asset: pRow.PhotoAssetID})
			if err != nil {
				return teacher, ctrl, homepageRenderResult{}, err
			}
			if excluded {
				pRow.PhotoAssetID = ""
			}
		}
		prof = &pRow
		bodyAssets, err = q.ListTeacherHomepageBodyAssets(ctx, pRow.ID)
		if err != nil {
			return teacher, ctrl, homepageRenderResult{}, err
		}
	} else if !errors.Is(perr, pgx.ErrNoRows) {
		return teacher, ctrl, homepageRenderResult{}, perr
	}
	rendered := renderTeacherHomepage(teacher.School, teacher.ShortCode, prof, bodyAssets, ctrl, al, reveal)
	return teacher, ctrl, rendered, nil
}

func (a *routes) teacherHomepageRoutes() {
	memberRead := catalogContent(appcore.CacheNoStore)
	memberProtected := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Required}
	memberNoStore := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.None, Consent: appcore.Required}
	adminRead := appcore.AdminPolicy(teacherHomepageRead, appcore.ScopeScoped)
	adminManage := appcore.AdminPolicy(teacherHomepageManage, appcore.ScopeScoped)
	adminRefresh := appcore.AdminPolicy(teacherHomepageRefresh, appcore.ScopeScoped)

	const memberBase = schoolPath + "/teachers/{short_code}/homepage"
	const adminBase = adminSchoolPath + "/teacher-homepage"

	// 1. Public member read of rendered teacher official homepage (with optional reveal_contacts).
	appcore.Register(a.API, op("GET", memberBase, "getTeacherHomepage"), memberRead, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
		RevealContacts bool `query:"reveal_contacts"`
	}) (*output[TeacherHomepagePublicResponse], error) {
		var resp TeacherHomepagePublicResponse
		uid := appcore.Current(ctx).ID
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			teacher, ctrl, rendered, err := a.loadRenderedTeacherHomepage(ctx, tx, in.School, in.Code, in.RevealContacts)
			if err != nil {
				return err
			}
			canManage := false
			if info, verr := a.VerifiedTeacher(ctx, tx, uid, teacher.SchoolID); verr == nil && info.Verified && slices.Contains(info.TeacherIDs, teacher.ID) {
				canManage = true
			}
			resp = TeacherHomepagePublicResponse{
				TeacherID:         teacher.ID,
				TeacherShortCode:  teacher.ShortCode,
				PageVisibility:    ctrl.PageVisibility,
				ContactsAvailable: rendered.ContactsAvailable,
				ContactsRevealed:  in.RevealContacts && rendered.ContactsAvailable,
				CanManage:         canManage,
				Profile:           rendered.Profile,
			}
			return nil
		})
		return catalogOutput(resp, err)
	})

	// 2. Binary effective portrait stream.
	appcore.Register(a.API, attachment.ImageOperation(memberBase+"/photo", "getTeacherHomepagePhoto"), memberRead, func(ctx context.Context, in *schoolCodeInput) (*attachment.StreamResponse, error) {
		var assetID string
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			_, _, rendered, err := a.loadRenderedTeacherHomepage(ctx, tx, in.School, in.Code, false)
			if err != nil {
				return err
			}
			assetID = rendered.EffectivePhotoID
			return nil
		})
		if err != nil {
			return nil, catalogError(err)
		}
		if assetID == "" {
			return nil, appcore.NotFound()
		}
		return a.streamAssetBlob(ctx, assetID)
	})

	// 3. Binary allowed body image stream.
	appcore.Register(a.API, attachment.ImageOperation(memberBase+"/images/{asset_id}", "getTeacherHomepageBodyImage"), memberRead, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
		AssetID string `path:"asset_id" format:"uuid"`
	}) (*attachment.StreamResponse, error) {
		allowed := false
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			_, _, rendered, err := a.loadRenderedTeacherHomepage(ctx, tx, in.School, in.Code, false)
			if err != nil {
				return err
			}
			_, allowed = rendered.AllowedBodyAssets[in.AssetID]
			return nil
		})
		if err != nil {
			return nil, catalogError(err)
		}
		if !allowed {
			return nil, appcore.NotFound()
		}
		return a.streamAssetBlob(ctx, in.AssetID)
	})

	// 4. Verified teacher self-service requests list & submit.
	appcore.Register(a.API, op("GET", memberBase+"/requests", "listMyTeacherHomepageRequests"), memberNoStore, func(ctx context.Context, in *schoolCodeInput) (*output[[]MyTeacherHomepageRequestItem], error) {
		uid := appcore.Current(ctx).ID
		items := []MyTeacherHomepageRequestItem{}
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			teacher, err := q.ResolveTeacherByShortCode(ctx, sqlc.ResolveTeacherByShortCodeParams{School: in.School, ShortCode: in.Code})
			if err != nil {
				return err
			}
			info, err := a.VerifiedTeacher(ctx, tx, uid, teacher.SchoolID)
			if err != nil {
				return err
			}
			if !info.Verified || !slices.Contains(info.TeacherIDs, teacher.ID) {
				return appcore.Forbidden()
			}
			rows, err := q.ListMyTeacherHomepageRequests(ctx, sqlc.ListMyTeacherHomepageRequestsParams{
				SchoolID:  teacher.SchoolID,
				TeacherID: teacher.ID,
				Uid:       uid,
			})
			if err != nil {
				return err
			}
			for _, r := range rows {
				var p TeacherHomepageRequestPayload
				if len(r.Payload) > 0 {
					_ = json.Unmarshal(r.Payload, &p)
				}
				p.HasPhoto = r.PhotoAssetID != ""
				item := MyTeacherHomepageRequestItem{
					ID:             r.ID,
					TicketNo:       r.TicketNo,
					State:          r.State,
					Reason:         r.Reason,
					Payload:        p,
					DecisionAction: r.DecisionAction,
					DecisionReason: r.DecisionReason,
					PhotoAssetID:   r.PhotoAssetID,
					CreatedAt:      r.CreatedAt.Time,
				}
				if r.DecidedAt.Valid {
					dt := r.DecidedAt.Time
					item.DecidedAt = &dt
				}
				items = append(items, item)
			}
			return nil
		})
		return catalogOutput(items, err)
	})

	appcore.Register(a.API, op("POST", memberBase+"/requests", "submitTeacherHomepageRequest"), memberProtected, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Kind         string              `json:"kind" enum:"hide,correction,supplement"`
			Rules        []HomepageFieldRule `json:"rules,omitempty" maxItems:"256"`
			PhotoAssetID string              `json:"photo_asset_id,omitempty" format:"uuid"`
			Reason       string              `json:"reason" minLength:"1" maxLength:"500"`
			Note         string              `json:"note,omitempty" maxLength:"1000"`
		}
	}) (*output[TeacherHomepageSubmissionReceipt], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		note := strings.TrimSpace(b.Note)
		if reason == "" {
			return nil, appcore.Invalid()
		}
		var normRules []HomepageFieldRule
		if len(b.Rules) > 0 {
			var err error
			normRules, err = normalizeFieldRules(b.Rules)
			if err != nil {
				return nil, catalogError(err)
			}
		}
		if b.Kind == "hide" {
			if len(normRules) > 0 || b.PhotoAssetID != "" {
				return nil, appcore.Invalid()
			}
		} else if len(normRules) == 0 && b.PhotoAssetID == "" {
			return nil, appcore.Invalid()
		}

		uid := appcore.Current(ctx).ID
		var teacher sqlc.ResolveTeacherByShortCodeRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.request:" + uid + ":" + in.School + ":" + in.Code,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
					return err
				}
				q := sqlc.New(tx)
				if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
				var err error
				teacher, err = q.ResolveTeacherByShortCode(ctx, sqlc.ResolveTeacherByShortCodeParams{School: in.School, ShortCode: in.Code})
				if err != nil {
					return err
				}
				info, err := a.VerifiedTeacher(ctx, tx, uid, teacher.SchoolID)
				if err != nil {
					return err
				}
				if !info.Verified || !slices.Contains(info.TeacherIDs, teacher.ID) {
					return appcore.Forbidden()
				}
				return nil
			},
		}, func(tx pgx.Tx) (TeacherHomepageSubmissionReceipt, error) {
			q := sqlc.New(tx)
			recent, err := q.CountRecentTeacherHomepageRequests(ctx, uid)
			if err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			if recent >= 10 {
				return TeacherHomepageSubmissionReceipt{}, appcore.NewError(429, "rate_limited", "Too many requests")
			}
			ctrl, err := loadTeacherControls(ctx, q, teacher.SchoolID, teacher.ID)
			if err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			if _, err := mergeHomepageRules(ctrl.Rules, normRules); err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			rev := ctrl.Revision
			if rev < 1 {
				rev = 1
			}
			payloadBytes, err := json.Marshal(TeacherHomepageRequestPayload{
				Kind:     b.Kind,
				Rules:    normRules,
				HasPhoto: b.PhotoAssetID != "",
				Note:     note,
			})
			if err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			taskID, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
				Module:     a.Module(),
				Kind:       "teacher_homepage_request",
				Sid:        teacher.SchoolID,
				Campus:     teacher.CampusID,
				Target:     teacher.ID,
				SearchText: teacherHomepageModerationSearch(teacher.Name, teacher.ShortCode, reason),
				Revision:   rev,
				Reporter:   uid,
				Reason:     reason,
				Payload:    payloadBytes,
			})
			if err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			if b.PhotoAssetID != "" {
				w, h, verr := a.validateAndBindUploadedPortrait(ctx, tx, uid, teacher.SchoolID, b.PhotoAssetID, taskID)
				if verr != nil {
					return TeacherHomepageSubmissionReceipt{}, verr
				}
				if err := q.InsertTeacherHomepageRequestAsset(ctx, sqlc.InsertTeacherHomepageRequestAssetParams{
					TaskID:       taskID,
					MediaAssetID: b.PhotoAssetID,
					Width:        w,
					Height:       h,
				}); err != nil {
					return TeacherHomepageSubmissionReceipt{}, err
				}
			}
			return TeacherHomepageSubmissionReceipt{TaskID: taskID}, nil
		})
		return catalogOutput(res, err)
	})

	// 5. Public member complaint against a visible teacher homepage.
	appcore.Register(a.API, op("POST", memberBase+"/complaints", "submitTeacherHomepageComplaint"), memberProtected, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Category string `json:"category" minLength:"1" maxLength:"80"`
			Reason   string `json:"reason" minLength:"1" maxLength:"500"`
		}
	}) (*output[TeacherHomepageSubmissionReceipt], error) {
		cat := moderation.CategoryCode(in.Body.Category)
		reason := strings.TrimSpace(in.Body.Reason)
		if cat == "" || reason == "" {
			return nil, appcore.Invalid()
		}
		uid := appcore.Current(ctx).ID
		var teacher sqlc.ResolveTeacherByShortCodeRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.complaint:" + uid + ":" + in.School + ":" + in.Code,
			Key:     in.Key,
			Request: in.Body,
			Authorize: func(tx pgx.Tx) error {
				if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
					return err
				}
				if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
				var err error
				teacher, err = sqlc.New(tx).ResolveTeacherByShortCode(ctx, sqlc.ResolveTeacherByShortCodeParams{School: in.School, ShortCode: in.Code})
				return err
			},
		}, func(tx pgx.Tx) (TeacherHomepageSubmissionReceipt, error) {
			_, ctrl, rendered, err := a.loadRenderedTeacherHomepage(ctx, tx, in.School, in.Code, true)
			if err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			if ctrl.PageVisibility != "visible" || rendered.Profile == nil {
				return TeacherHomepageSubmissionReceipt{}, appcore.NotFound()
			}
			taskID, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
				Module:     a.Module(),
				Kind:       "teacher_homepage_complaint",
				Sid:        teacher.SchoolID,
				Campus:     teacher.CampusID,
				Target:     teacher.ID,
				SearchText: teacherHomepageModerationSearch(teacher.Name, teacher.ShortCode, reason),
				Revision:   rendered.DisplayRevision,
				Reporter:   uid,
				Category:   cat,
				Reason:     reason,
			})
			if err != nil {
				return TeacherHomepageSubmissionReceipt{}, err
			}
			return TeacherHomepageSubmissionReceipt{TaskID: taskID}, nil
		})
		return catalogOutput(res, err)
	})

	// 6. Admin moderation preview of request photo [BIN].
	appcore.Register(a.API, attachment.ImageOperation("/api/v1/admin/teacher-homepage/requests/{task_id}/photo", "previewTeacherHomepageRequestPhoto"), appcore.AdminPolicy("moderation.decide", appcore.ScopeResource), func(ctx context.Context, in *struct {
		TaskID string `path:"task_id" format:"uuid"`
	}) (*attachment.StreamResponse, error) {
		var assetID string
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			task, err := moderation.Get(ctx, tx, in.TaskID)
			if err != nil {
				return err
			}
			if task.Module != a.Module() || task.ContentKind != "teacher_homepage_request" {
				return appcore.NotFound()
			}
			if !appcore.CurrentSession(ctx).Allows("moderation.decide", appcore.ModuleScope(task.School, task.Campus, task.Module)) {
				return appcore.Forbidden()
			}
			ra, err := sqlc.New(tx).GetTeacherHomepageRequestAsset(ctx, in.TaskID)
			if err != nil {
				return err
			}
			sid, err := sqlc.New(tx).GetActiveSchoolIDBySlug(ctx, task.School)
			if err != nil {
				return err
			}
			excluded, err := sqlc.New(tx).TeacherPhotoExcluded(ctx, sqlc.TeacherPhotoExcludedParams{Sid: sid, Asset: ra.MediaAssetID})
			if err != nil {
				return err
			}
			if excluded {
				return appcore.NotFound()
			}
			assetID = ra.MediaAssetID
			return nil
		})
		if err != nil {
			return nil, catalogError(err)
		}
		return a.streamAssetBlob(ctx, assetID)
	})

	// 7. Admin sites CRUD.
	appcore.Register(a.API, op("GET", adminBase+"/sites", "listAdminTeacherHomepageSites"), adminRead, func(ctx context.Context, in *TeacherHomepageSchoolInput) (*output[TeacherHomepageSitesResponse], error) {
		sid, err := a.Queries().GetActiveSchoolIDBySlug(ctx, in.School)
		if err != nil {
			return nil, catalogError(err)
		}
		rows, err := a.Queries().ListTeacherHomepageSites(ctx, sid)
		if err != nil {
			return nil, catalogError(err)
		}
		items := make([]TeacherHomepageSite, 0, len(rows))
		for _, r := range rows {
			days := r.ScheduleDays
			if days == nil {
				days = []int16{}
			}
			items = append(items, TeacherHomepageSite{
				ID: r.ID, SchoolID: r.SchoolID, Code: r.Code, Name: r.Name, BaseURL: r.BaseUrl,
				AdapterKey: r.AdapterKey, Enabled: r.Enabled, ScheduleEnabled: r.ScheduleEnabled,
				ScheduleDays: days, ScheduleStartMinute: r.ScheduleStartMinute,
				ScheduleWindowMinutes: r.ScheduleWindowMinutes, ScheduleTimezone: r.ScheduleTimezone,
				Revision: r.Revision, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
			})
		}
		return catalogOutput(TeacherHomepageSitesResponse{
			Items:             items,
			AvailableAdapters: a.TeacherHomepageAdapterKeys(),
		}, nil)
	})

	appcore.Register(a.API, op("POST", adminBase+"/sites", "createAdminTeacherHomepageSite"), adminManage, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			appcore.ReasonInput
			Code                  string  `json:"code" pattern:"^[a-z0-9][a-z0-9_-]{1,47}$"`
			Name                  string  `json:"name" minLength:"1" maxLength:"120"`
			BaseURL               string  `json:"base_url" minLength:"9" maxLength:"512"`
			AdapterKey            string  `json:"adapter_key,omitempty" maxLength:"64"`
			Enabled               *bool   `json:"enabled,omitempty"`
			ScheduleEnabled       *bool   `json:"schedule_enabled,omitempty"`
			ScheduleDays          []int16 `json:"schedule_days,omitempty" maxItems:"28"`
			ScheduleStartMinute   *int32  `json:"schedule_start_minute,omitempty" minimum:"0" maximum:"1439"`
			ScheduleWindowMinutes *int32  `json:"schedule_window_minutes,omitempty" minimum:"5" maximum:"120"`
			ScheduleTimezone      string  `json:"schedule_timezone,omitempty" maxLength:"64"`
		}
	}) (*output[TeacherHomepageSite], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		enabled := true
		if b.Enabled != nil {
			enabled = *b.Enabled
		}
		schedEnabled := false
		if b.ScheduleEnabled != nil {
			schedEnabled = *b.ScheduleEnabled
		}
		days := b.ScheduleDays
		if len(days) == 0 {
			days = []int16{1}
		}
		startMin := int32(690)
		if b.ScheduleStartMinute != nil {
			startMin = *b.ScheduleStartMinute
		}
		winMin := int32(15)
		if b.ScheduleWindowMinutes != nil {
			winMin = *b.ScheduleWindowMinutes
		}
		tz := strings.TrimSpace(b.ScheduleTimezone)
		if tz == "" {
			tz = "Asia/Shanghai"
		}
		if err := validSiteSchedule(days, startMin, winMin, tz); err != nil {
			return nil, catalogError(err)
		}
		slices.Sort(days)
		uid := appcore.Current(ctx).ID
		var schoolID string
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.site.create:" + uid + ":" + in.School,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				s, err := decode[School](sqlc.New(tx).LockSchoolShare(ctx, in.School))
				if err != nil {
					return err
				}
				schoolID = s.ID
				_, err = appcore.AuthorizeInTx(ctx, tx, teacherHomepageManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (TeacherHomepageSite, error) {
			q := sqlc.New(tx)
			al, err := loadSchoolAllowlist(ctx, q, schoolID)
			if err != nil {
				return TeacherHomepageSite{}, err
			}
			baseURL, err := validateHTTPSURLForDomains(b.BaseURL, al.AllowedDomains, 512)
			if err != nil {
				return TeacherHomepageSite{}, ErrInvalid
			}
			row, err := q.CreateTeacherHomepageSite(ctx, sqlc.CreateTeacherHomepageSiteParams{
				SchoolID:              schoolID,
				Code:                  strings.TrimSpace(b.Code),
				Name:                  strings.TrimSpace(b.Name),
				BaseUrl:               baseURL,
				AdapterKey:            strings.TrimSpace(b.AdapterKey),
				Enabled:               enabled,
				ScheduleEnabled:       schedEnabled,
				ScheduleDays:          days,
				ScheduleStartMinute:   startMin,
				ScheduleWindowMinutes: winMin,
				ScheduleTimezone:      tz,
				ActorID:               uid,
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return TeacherHomepageSite{}, ErrConflict
			}
			if err != nil {
				return TeacherHomepageSite{}, err
			}
			out := TeacherHomepageSite{
				ID: row.ID, SchoolID: row.SchoolID, Code: row.Code, Name: row.Name, BaseURL: row.BaseUrl,
				AdapterKey: row.AdapterKey, Enabled: row.Enabled, ScheduleEnabled: row.ScheduleEnabled,
				ScheduleDays: row.ScheduleDays, ScheduleStartMinute: row.ScheduleStartMinute,
				ScheduleWindowMinutes: row.ScheduleWindowMinutes, ScheduleTimezone: row.ScheduleTimezone,
				Revision: row.Revision, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "teacher_homepage.site.create",
				Kind:   "teacher_homepage_site",
				Target: out.ID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	appcore.Register(a.API, op("PATCH", adminBase+"/sites/{id}", "updateAdminTeacherHomepageSite"), adminManage, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		ID   string `path:"id" format:"uuid"`
		Body struct {
			appcore.ReasonInput
			appcore.ExpectedRevision
			Name                  *string  `json:"name,omitempty" minLength:"1" maxLength:"120"`
			BaseURL               *string  `json:"base_url,omitempty" minLength:"9" maxLength:"512"`
			AdapterKey            *string  `json:"adapter_key,omitempty" maxLength:"64"`
			Enabled               *bool    `json:"enabled,omitempty"`
			ScheduleEnabled       *bool    `json:"schedule_enabled,omitempty"`
			ScheduleDays          *[]int16 `json:"schedule_days,omitempty" maxItems:"28"`
			ScheduleStartMinute   *int32   `json:"schedule_start_minute,omitempty" minimum:"0" maximum:"1439"`
			ScheduleWindowMinutes *int32   `json:"schedule_window_minutes,omitempty" minimum:"5" maximum:"120"`
			ScheduleTimezone      *string  `json:"schedule_timezone,omitempty" maxLength:"64"`
		}
	}) (*output[TeacherHomepageSite], error) {
		b := in.Body
		var out TeacherHomepageSite
		err := a.Audited(ctx, b.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			s, err := decode[School](q.LockSchoolShare(ctx, in.School))
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			cur, err := q.LockTeacherHomepageSite(ctx, sqlc.LockTeacherHomepageSiteParams{SchoolID: s.ID, ID: in.ID})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, teacherHomepageManage, in.AuthorizationScope(), b.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if cur.Revision != b.Expected {
				return appcore.AuditEvent{}, ErrConflict
			}
			name, baseURL, adapterKey := cur.Name, cur.BaseUrl, cur.AdapterKey
			enabled, schedEnabled := cur.Enabled, cur.ScheduleEnabled
			days := cur.ScheduleDays
			startMin, winMin, tz := cur.ScheduleStartMinute, cur.ScheduleWindowMinutes, cur.ScheduleTimezone
			if b.Name != nil {
				name = strings.TrimSpace(*b.Name)
				if name == "" {
					return appcore.AuditEvent{}, ErrInvalid
				}
			}
			if b.BaseURL != nil {
				al, err := loadSchoolAllowlist(ctx, q, s.ID)
				if err != nil {
					return appcore.AuditEvent{}, err
				}
				baseURL, err = validateHTTPSURLForDomains(*b.BaseURL, al.AllowedDomains, 512)
				if err != nil {
					return appcore.AuditEvent{}, ErrInvalid
				}
			}
			if b.AdapterKey != nil {
				adapterKey = strings.TrimSpace(*b.AdapterKey)
			}
			if b.Enabled != nil {
				enabled = *b.Enabled
			}
			if b.ScheduleEnabled != nil {
				schedEnabled = *b.ScheduleEnabled
			}
			if b.ScheduleDays != nil {
				days = slices.Clone(*b.ScheduleDays)
				slices.Sort(days)
			}
			if b.ScheduleStartMinute != nil {
				startMin = *b.ScheduleStartMinute
			}
			if b.ScheduleWindowMinutes != nil {
				winMin = *b.ScheduleWindowMinutes
			}
			if b.ScheduleTimezone != nil {
				tz = strings.TrimSpace(*b.ScheduleTimezone)
			}
			if err := validSiteSchedule(days, startMin, winMin, tz); err != nil {
				return appcore.AuditEvent{}, err
			}
			row, err := q.UpdateTeacherHomepageSite(ctx, sqlc.UpdateTeacherHomepageSiteParams{
				SchoolID:              s.ID,
				ID:                    cur.ID,
				Name:                  name,
				BaseUrl:               baseURL,
				AdapterKey:            adapterKey,
				Enabled:               enabled,
				ScheduleEnabled:       schedEnabled,
				ScheduleDays:          days,
				ScheduleStartMinute:   startMin,
				ScheduleWindowMinutes: winMin,
				ScheduleTimezone:      tz,
				ActorID:               appcore.Current(ctx).ID,
			})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			out = TeacherHomepageSite{
				ID: row.ID, SchoolID: row.SchoolID, Code: row.Code, Name: row.Name, BaseURL: row.BaseUrl,
				AdapterKey: row.AdapterKey, Enabled: row.Enabled, ScheduleEnabled: row.ScheduleEnabled,
				ScheduleDays: row.ScheduleDays, ScheduleStartMinute: row.ScheduleStartMinute,
				ScheduleWindowMinutes: row.ScheduleWindowMinutes, ScheduleTimezone: row.ScheduleTimezone,
				Revision: row.Revision, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
			}
			if qerr := requestDirectory(ctx, a.API, tx, in.School); qerr != nil {
				return appcore.AuditEvent{}, qerr
			}
			return appcore.AuditEvent{
				Action: "teacher_homepage.site.update",
				Kind:   "teacher_homepage_site",
				Target: out.ID,
				Scope:  in.AuthorizationScope(),
				Before: cur,
				After:  out,
			}, nil
		})
		return catalogOutput(out, err)
	})

	// 8. Admin allowlist GET / PUT.
	appcore.Register(a.API, op("GET", adminBase+"/allowlist", "getAdminTeacherHomepageAllowlist"), adminRead, func(ctx context.Context, in *TeacherHomepageSchoolInput) (*output[TeacherHomepageAllowlistResponse], error) {
		sid, err := a.Queries().GetActiveSchoolIDBySlug(ctx, in.School)
		if err != nil {
			return nil, catalogError(err)
		}
		al, err := loadSchoolAllowlist(ctx, a.Queries(), sid)
		if err != nil {
			return nil, catalogError(err)
		}
		return catalogOutput(TeacherHomepageAllowlistResponse{
			SchoolID:             sid,
			AllowedDomains:       al.AllowedDomains,
			AllowedFields:        al.AllowedFields,
			FieldsCustomized:     al.FieldsCustomized,
			ExcludedPhotoSHA256s: al.ExcludedPhotoSHA256s,
			Revision:             al.Revision,
			UpdatedAt:            al.UpdatedAt,
		}, nil)
	})

	appcore.Register(a.API, op("PUT", adminBase+"/allowlist", "putAdminTeacherHomepageAllowlist"), adminManage, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			appcore.ReasonInput
			ExpectedRevision     int32                   `json:"expected_revision" minimum:"0"`
			AllowedDomains       []string                `json:"allowed_domains" maxItems:"64" nullable:"false"`
			AllowedFields        []HomepageFieldSelector `json:"allowed_fields,omitempty" maxItems:"256"`
			FieldsCustomized     *bool                   `json:"fields_customized,omitempty"`
			ExcludedPhotoSHA256s []string                `json:"excluded_photo_sha256s" maxItems:"200" nullable:"false"`
		}
	}) (*output[TeacherHomepageAllowlistResponse], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		domains, err := normalizeAllowedDomains(b.AllowedDomains)
		if err != nil {
			return nil, catalogError(err)
		}
		excluded, err := normalizeExcludedSHA256s(b.ExcludedPhotoSHA256s)
		if err != nil {
			return nil, catalogError(err)
		}
		customized := b.FieldsCustomized != nil && *b.FieldsCustomized
		var fields []HomepageFieldSelector
		if customized {
			fields, err = normalizeFieldSelectors(b.AllowedFields)
			if err != nil {
				return nil, catalogError(err)
			}
		} else {
			fields = []HomepageFieldSelector{}
		}
		fieldsJSON, err := json.Marshal(fields)
		if err != nil {
			return nil, err
		}
		uid := appcore.Current(ctx).ID
		var schoolID string
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.allowlist.put:" + uid + ":" + in.School,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				s, err := decode[School](sqlc.New(tx).LockSchool(ctx, in.School))
				if err != nil {
					return err
				}
				schoolID = s.ID
				_, err = appcore.AuthorizeInTx(ctx, tx, teacherHomepageManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (TeacherHomepageAllowlistResponse, error) {
			q := sqlc.New(tx)
			var before any
			cur, err := q.LockTeacherHomepageAllowlist(ctx, schoolID)
			if errors.Is(err, pgx.ErrNoRows) {
				if b.ExpectedRevision != 0 {
					return TeacherHomepageAllowlistResponse{}, ErrConflict
				}
			} else if err != nil {
				return TeacherHomepageAllowlistResponse{}, err
			} else {
				if cur.Revision != b.ExpectedRevision {
					return TeacherHomepageAllowlistResponse{}, ErrConflict
				}
				before = cur
			}
			saved, err := q.UpsertTeacherHomepageAllowlist(ctx, sqlc.UpsertTeacherHomepageAllowlistParams{
				SchoolID:             schoolID,
				AllowedDomains:       domains,
				AllowedFields:        fieldsJSON,
				FieldsCustomized:     customized,
				ExcludedPhotoSha256s: excluded,
				ActorID:              uid,
			})
			if err != nil {
				return TeacherHomepageAllowlistResponse{}, err
			}
			if len(excluded) > 0 {
				targets, err := q.DetachExcludedTeacherPhotos(ctx, sqlc.DetachExcludedTeacherPhotosParams{Sid: schoolID, Hashes: excluded, Uid: uid})
				if err != nil {
					return TeacherHomepageAllowlistResponse{}, err
				}
				if len(targets) > 0 {
					if err := attachment.Release(ctx, tx, "", "teacher_homepage", targets...); err != nil {
						return TeacherHomepageAllowlistResponse{}, err
					}
				}
			}
			effFields := defaultHomepageAllowedFields()
			if saved.FieldsCustomized {
				effFields = fields
			}
			u := saved.UpdatedAt.Time
			out := TeacherHomepageAllowlistResponse{
				SchoolID:             saved.SchoolID,
				AllowedDomains:       saved.AllowedDomains,
				AllowedFields:        effFields,
				FieldsCustomized:     saved.FieldsCustomized,
				ExcludedPhotoSHA256s: saved.ExcludedPhotoSha256s,
				Revision:             saved.Revision,
				UpdatedAt:            &u,
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "teacher_homepage.allowlist.put",
				Kind:   "teacher_homepage_allowlist",
				Target: schoolID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				Before: before,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	// 9. Admin matches queue & decision.
	appcore.Register(a.API, op("GET", adminBase+"/matches", "listAdminTeacherHomepageMatches"), adminRead, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		Status string `query:"status" enum:"pending,decided,all" default:"pending"`
		Reason string `query:"reason" maxLength:"64"`
		Q      string `query:"q" maxLength:"128"`
		Cursor string `query:"cursor" format:"uuid"`
		Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	}) (*output[TeacherHomepageMatchesPage], error) {
		sid, err := a.Queries().GetActiveSchoolIDBySlug(ctx, in.School)
		if err != nil {
			return nil, catalogError(err)
		}
		rows, err := a.Queries().ListTeacherHomepageMatches(ctx, sqlc.ListTeacherHomepageMatchesParams{
			SchoolID: sid,
			Status:   in.Status,
			Reason:   strings.TrimSpace(in.Reason),
			Q:        strings.TrimSpace(in.Q),
			AfterID:  in.Cursor,
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return nil, catalogError(err)
		}
		page := TeacherHomepageMatchesPage{Items: make([]TeacherHomepageMatchItem, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				page.NextCursor = rows[i-1].ID
				break
			}
			item, derr := decode[TeacherHomepageMatchItem](r.Item, nil)
			if derr != nil {
				return nil, derr
			}
			page.Items = append(page.Items, item)
		}
		return catalogOutput(page, nil)
	})

	appcore.Register(a.API, op("PUT", adminBase+"/matches/{profile_id}/decision", "decideAdminTeacherHomepageMatch"), adminManage, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		ProfileID string `path:"profile_id" format:"uuid"`
		Key       string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body      struct {
			appcore.ReasonInput
			ExpectedRevision int32  `json:"expected_revision" minimum:"0"`
			Action           string `json:"action" enum:"bind,reject,revoke"`
			TeacherID        string `json:"teacher_id,omitempty" format:"uuid"`
		}
	}) (*output[MatchDecisionSummary], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		if (b.Action == "bind") != (b.TeacherID != "") {
			return nil, appcore.Invalid()
		}
		uid := appcore.Current(ctx).ID
		var schoolID string
		var present bool
		var cur sqlc.LockTeacherHomepageMatchDecisionRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.match.decide:" + uid + ":" + in.School + ":" + in.ProfileID,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				s, err := decode[School](sqlc.New(tx).LockSchoolShare(ctx, in.School))
				if err != nil {
					return err
				}
				schoolID = s.ID
				q := sqlc.New(tx)
				profile, err := q.LockTeacherHomepageProfile(ctx, sqlc.LockTeacherHomepageProfileParams{SchoolID: schoolID, ID: in.ProfileID})
				if err != nil {
					return err
				}
				present = profile.Present
				cur, err = q.LockTeacherHomepageMatchDecision(ctx, sqlc.LockTeacherHomepageMatchDecisionParams{
					SchoolID:  schoolID,
					ProfileID: in.ProfileID,
				})
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				_, err = appcore.AuthorizeInTx(ctx, tx, teacherHomepageManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (MatchDecisionSummary, error) {
			q := sqlc.New(tx)
			if !present && b.Action == "bind" {
				return MatchDecisionSummary{}, ErrConflict
			}
			var teacherName, teacherShortCode string
			if b.TeacherID != "" {
				trow, err := q.ResolveTeacherByID(ctx, sqlc.ResolveTeacherByIDParams{School: in.School, ID: b.TeacherID})
				if errors.Is(err, pgx.ErrNoRows) || (err == nil && trow.Status != "active") {
					return MatchDecisionSummary{}, ErrInvalid
				}
				if err != nil {
					return MatchDecisionSummary{}, err
				}
				teacherName, teacherShortCode = trow.Name, trow.ShortCode
			}
			var before any
			if cur.Revision != b.ExpectedRevision {
				return MatchDecisionSummary{}, ErrConflict
			}
			if cur.Revision != 0 {
				before = cur
			}
			saved, err := q.UpsertTeacherHomepageMatchDecision(ctx, sqlc.UpsertTeacherHomepageMatchDecisionParams{
				SchoolID:  schoolID,
				ProfileID: in.ProfileID,
				Action:    b.Action,
				TeacherID: b.TeacherID,
				ActorID:   uid,
				Reason:    reason,
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return MatchDecisionSummary{}, ErrConflict
			}
			if err != nil {
				return MatchDecisionSummary{}, err
			}
			var tidPtr *string
			if saved.TeacherID != "" {
				v := saved.TeacherID
				tidPtr = &v
			}
			out := MatchDecisionSummary{
				Action:           saved.Action,
				TeacherID:        tidPtr,
				TeacherName:      teacherName,
				TeacherShortCode: teacherShortCode,
				Revision:         saved.Revision,
				Reason:           saved.Reason,
				UpdatedAt:        saved.UpdatedAt.Time,
			}
			if qerr := requestDirectory(ctx, a.API, tx, in.School); qerr != nil {
				return out, qerr
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "teacher_homepage.match.decide",
				Kind:   "teacher_homepage_match",
				Target: in.ProfileID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				Before: before,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	// 10. Admin per-teacher controls & override photo.
	const controlsPath = adminSchoolPath + "/teachers/{teacher_id}/homepage-controls"
	appcore.Register(a.API, op("GET", controlsPath, "getAdminTeacherHomepageControls"), adminRead, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		TeacherID string `path:"teacher_id" format:"uuid"`
	}) (*output[TeacherHomepageControlsResponse], error) {
		var resp TeacherHomepageControlsResponse
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			teacher, err := q.ResolveTeacherByID(ctx, sqlc.ResolveTeacherByIDParams{School: in.School, ID: in.TeacherID})
			if err != nil {
				return err
			}
			ctrl, err := loadTeacherControls(ctx, q, teacher.SchoolID, teacher.ID)
			if err != nil {
				return err
			}
			var sourceView *TeacherHomepageProfileView
			pRow, perr := q.GetEffectiveTeacherHomepageProfile(ctx, sqlc.GetEffectiveTeacherHomepageProfileParams{
				SchoolID:  teacher.SchoolID,
				TeacherID: teacher.ID,
			})
			if perr == nil {
				var extra []appcore.TeacherHomepageField
				var secs []appcore.TeacherHomepageSection
				_ = json.Unmarshal(pRow.ExtraFields, &extra)
				_ = json.Unmarshal(pRow.Sections, &secs)
				if extra == nil {
					extra = []appcore.TeacherHomepageField{}
				}
				if secs == nil {
					secs = []appcore.TeacherHomepageSection{}
				}
				sup := pRow.Supervisors
				if sup == nil {
					sup = []string{}
				}
				ft := pRow.FetchedAt.Time
				sourceView = &TeacherHomepageProfileView{
					SourceURL:      pRow.SourceUrl,
					Name:           pRow.Name,
					Unit:           pRow.Unit,
					Position:       pRow.Position,
					Education:      pRow.Education,
					Degree:         pRow.Degree,
					Discipline:     pRow.Discipline,
					Email:          pRow.Email,
					Phone:          pRow.Phone,
					OfficeLocation: pRow.OfficeLocation,
					HireDate:       pRow.HireDate,
					BiographyHTML:  pRow.BiographyHtml,
					ResearchHTML:   pRow.ResearchHtml,
					Supervisors:    sup,
					ExtraFields:    extra,
					Sections:       secs,
					BodyMedia:      []HomepageBodyMediaItem{},
					FetchedAt:      &ft,
				}
			} else if !errors.Is(perr, pgx.ErrNoRows) {
				return perr
			}
			resp = TeacherHomepageControlsResponse{
				TeacherID:        teacher.ID,
				TeacherShortCode: teacher.ShortCode,
				TeacherName:      teacher.Name,
				Source:           sourceView,
				Controls: TeacherHomepageControlsState{
					SchoolID:             teacher.SchoolID,
					TeacherID:            teacher.ID,
					PageVisibility:       ctrl.PageVisibility,
					Independent:          ctrl.Independent,
					Rules:                ctrl.Rules,
					OverridePhotoAssetID: ctrl.OverridePhotoAssetID,
					OverridePhotoWidth:   ctrl.OverridePhotoWidth,
					OverridePhotoHeight:  ctrl.OverridePhotoHeight,
					Revision:             ctrl.Revision,
					UpdatedAt:            ctrl.UpdatedAt,
				},
			}
			return nil
		})
		return catalogOutput(resp, err)
	})

	appcore.Register(a.API, op("PUT", controlsPath, "putAdminTeacherHomepageControls"), adminManage, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		TeacherID string `path:"teacher_id" format:"uuid"`
		Key       string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body      struct {
			appcore.ReasonInput
			ExpectedRevision     int32               `json:"expected_revision" minimum:"0"`
			PageVisibility       string              `json:"page_visibility" enum:"visible,hidden,stopped"`
			Independent          *bool               `json:"independent,omitempty"`
			Rules                []HomepageFieldRule `json:"rules" maxItems:"256" nullable:"false"`
			OverridePhotoAssetID *string             `json:"override_photo_asset_id,omitempty"`
		}
	}) (*output[TeacherHomepageControlsState], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		normRules, err := normalizeFieldRules(b.Rules)
		if err != nil {
			return nil, catalogError(err)
		}
		rulesJSON, err := json.Marshal(normRules)
		if err != nil {
			return nil, err
		}
		uid := appcore.Current(ctx).ID
		var teacher sqlc.ResolveTeacherByIDRow
		var cur sqlc.LockTeacherHomepageControlsRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.controls.put:" + uid + ":" + in.School + ":" + in.TeacherID,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				q := sqlc.New(tx)
				if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
				var err error
				teacher, err = q.ResolveTeacherByID(ctx, sqlc.ResolveTeacherByIDParams{School: in.School, ID: in.TeacherID})
				if err != nil {
					return err
				}
				if _, err := q.LockTeacher(ctx, sqlc.LockTeacherParams{SchoolID: teacher.SchoolID, ID: teacher.ID}); err != nil {
					return err
				}
				cur, err = q.LockTeacherHomepageControls(ctx, sqlc.LockTeacherHomepageControlsParams{
					SchoolID:  teacher.SchoolID,
					TeacherID: teacher.ID,
				})
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				_, err = appcore.AuthorizeInTx(ctx, tx, teacherHomepageManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (TeacherHomepageControlsState, error) {
			q := sqlc.New(tx)
			var before any

			curIndep := false
			curPhotoID := ""
			var curPhotoW, curPhotoH pgtype.Int4

			if cur.Revision != b.ExpectedRevision {
				return TeacherHomepageControlsState{}, ErrConflict
			}
			if cur.Revision != 0 {

				curIndep = cur.Independent
				curPhotoID = cur.OverridePhotoAssetID
				curPhotoW = cur.OverridePhotoWidth
				curPhotoH = cur.OverridePhotoHeight
				before = cur
			}

			nextIndep := curIndep
			if b.Independent != nil {
				nextIndep = *b.Independent
			}
			nextPhotoID := curPhotoID
			nextPhotoW, nextPhotoH := curPhotoW, curPhotoH
			if b.OverridePhotoAssetID != nil {
				want := strings.TrimSpace(*b.OverridePhotoAssetID)
				if want == "" {
					nextPhotoID = ""
					nextPhotoW = pgtype.Int4{}
					nextPhotoH = pgtype.Int4{}
				} else if want != curPhotoID {
					w, h, verr := a.validateAndBindUploadedPortrait(ctx, tx, uid, teacher.SchoolID, want, teacher.ID)
					if verr != nil {
						return TeacherHomepageControlsState{}, verr
					}
					nextPhotoID = want
					nextPhotoW = pgtype.Int4{Int32: w, Valid: true}
					nextPhotoH = pgtype.Int4{Int32: h, Valid: true}
				}
			}

			saved, err := q.UpsertTeacherHomepageControls(ctx, sqlc.UpsertTeacherHomepageControlsParams{
				SchoolID:             teacher.SchoolID,
				TeacherID:            teacher.ID,
				PageVisibility:       b.PageVisibility,
				Independent:          nextIndep,
				Rules:                rulesJSON,
				OverridePhotoAssetID: nextPhotoID,
				OverridePhotoWidth:   nextPhotoW,
				OverridePhotoHeight:  nextPhotoH,
				ActorID:              uid,
			})
			if err != nil {
				return TeacherHomepageControlsState{}, err
			}
			if curPhotoID != "" && curPhotoID != nextPhotoID {
				if err := attachment.Release(ctx, tx, "", "teacher_homepage", teacher.ID); err != nil {
					return TeacherHomepageControlsState{}, err
				}
			}
			u := saved.UpdatedAt.Time
			out := TeacherHomepageControlsState{
				SchoolID:             saved.SchoolID,
				TeacherID:            saved.TeacherID,
				PageVisibility:       saved.PageVisibility,
				Independent:          saved.Independent,
				Rules:                normRules,
				OverridePhotoAssetID: saved.OverridePhotoAssetID,
				OverridePhotoWidth:   saved.OverridePhotoWidth.Int32,
				OverridePhotoHeight:  saved.OverridePhotoHeight.Int32,
				Revision:             saved.Revision,
				UpdatedAt:            &u,
			}
			if qerr := requestDirectory(ctx, a.API, tx, in.School); qerr != nil {
				return out, qerr
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "teacher_homepage.controls.put",
				Kind:   "teacher_homepage_controls",
				Target: teacher.ID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				Before: before,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	// 11. Admin refresh runs list & manual trigger.
	appcore.Register(a.API, op("GET", adminBase+"/refresh-runs", "listAdminTeacherHomepageRefreshRuns"), adminRead, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		Limit int32 `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*output[TeacherHomepageRefreshRunsResponse], error) {
		sid, err := a.Queries().GetActiveSchoolIDBySlug(ctx, in.School)
		if err != nil {
			return nil, catalogError(err)
		}
		rows, err := a.Queries().ListTeacherHomepageRefreshRuns(ctx, sqlc.ListTeacherHomepageRefreshRunsParams{
			SchoolID: sid,
			PageSize: in.Limit,
		})
		if err != nil {
			return nil, catalogError(err)
		}
		stats, err := a.Queries().ListMatchedSiteStats(ctx, sqlc.ListMatchedSiteStatsParams{SchoolID: sid})
		if err != nil {
			return nil, catalogError(err)
		}
		items := make([]TeacherHomepageRefreshRun, 0, len(rows))
		for _, r := range rows {
			var diag map[string]any
			if len(r.Diagnostic) > 0 {
				_ = json.Unmarshal(r.Diagnostic, &diag)
			}
			item := TeacherHomepageRefreshRun{
				ID:             r.ID,
				SchoolID:       r.SchoolID,
				SiteID:         r.SiteID,
				RiverJobID:     r.RiverJobID,
				Mode:           r.Mode,
				Trigger:        r.Trigger,
				Status:         r.Status,
				RequestedBy:    r.RequestedBy,
				RequestedAt:    r.RequestedAt.Time,
				DeadlineAt:     r.DeadlineAt.Time,
				DurationMs:     r.DurationMs,
				RequestsCount:  r.RequestsCount,
				SitesFetched:   r.SitesFetched,
				MatchedCount:   r.MatchedCount,
				UnmatchedCount: r.UnmatchedCount,
				FailureReason:  r.FailureReason,
				Diagnostic:     diag,
			}
			if r.StartedAt.Valid {
				t := r.StartedAt.Time
				item.StartedAt = &t
			}
			if r.FinishedAt.Valid {
				t := r.FinishedAt.Time
				item.FinishedAt = &t
			}
			items = append(items, item)
		}
		return catalogOutput(TeacherHomepageRefreshRunsResponse{
			Items:          items,
			MatchedCount:   stats.MatchedCount,
			UnmatchedCount: stats.UnmatchedCount,
		}, nil)
	})

	appcore.Register(a.API, op("POST", adminBase+"/refresh-runs", "triggerAdminTeacherHomepageRefresh"), adminRefresh, func(ctx context.Context, in *struct {
		TeacherHomepageSchoolInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			appcore.ReasonInput
			Mode   string `json:"mode" enum:"incremental,full" default:"incremental"`
			SiteID string `json:"site_id,omitempty" format:"uuid"`
		}
	}) (*output[TeacherHomepageRefreshRun], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		mode := b.Mode
		if mode == "" {
			mode = "incremental"
		}
		uid := appcore.Current(ctx).ID
		var schoolID string
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "thp.refresh.trigger:" + uid + ":" + in.School,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				s, err := decode[School](sqlc.New(tx).LockSchoolShare(ctx, in.School))
				if err != nil {
					return err
				}
				schoolID = s.ID
				_, err = appcore.AuthorizeInTx(ctx, tx, teacherHomepageRefresh, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (TeacherHomepageRefreshRun, error) {
			q := sqlc.New(tx)
			if b.SiteID != "" {
				if _, err := q.GetTeacherHomepageSite(ctx, sqlc.GetTeacherHomepageSiteParams{SchoolID: schoolID, ID: b.SiteID}); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return TeacherHomepageRefreshRun{}, ErrInvalid
					}
					return TeacherHomepageRefreshRun{}, err
				}
			}
			deadline := time.Now().UTC().Add(homepageRefreshTimeout)
			created, err := q.CreateTeacherHomepageRefreshRun(ctx, sqlc.CreateTeacherHomepageRefreshRunParams{
				SchoolID:    schoolID,
				SiteID:      b.SiteID,
				Mode:        mode,
				Trigger:     "manual",
				RequestedBy: uid,
				DeadlineAt:  pgtype.Timestamptz{Time: deadline, Valid: true},
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return TeacherHomepageRefreshRun{}, ErrConflict
			}
			if err != nil {
				return TeacherHomepageRefreshRun{}, err
			}
			var jobID int64
			if a.River() != nil {
				inserted, jerr := a.River().InsertTx(ctx, tx, RunTeacherHomepageRefreshArgs{RunID: created.ID}, &river.InsertOpts{
					Queue:       "catalog",
					MaxAttempts: 1,
				})
				if jerr != nil {
					return TeacherHomepageRefreshRun{}, jerr
				}
				jobID = inserted.Job.ID
				if err := q.SetTeacherHomepageRefreshRunJobID(ctx, sqlc.SetTeacherHomepageRefreshRunJobIDParams{
					ID:    created.ID,
					JobID: jobID,
				}); err != nil {
					return TeacherHomepageRefreshRun{}, err
				}
			}
			out := TeacherHomepageRefreshRun{
				ID:          created.ID,
				SchoolID:    created.SchoolID,
				SiteID:      created.SiteID,
				RiverJobID:  jobID,
				Mode:        created.Mode,
				Trigger:     created.Trigger,
				Status:      created.Status,
				RequestedBy: uid,
				RequestedAt: created.RequestedAt.Time,
				DeadlineAt:  created.DeadlineAt.Time,
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "teacher_homepage.refresh.trigger",
				Kind:   "teacher_homepage_refresh_run",
				Target: out.ID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})
}
