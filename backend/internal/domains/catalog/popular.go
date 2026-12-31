package catalog

import (
	"context"
	"errors"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type PopularItem struct {
	ID          string    `json:"id" format:"uuid"`
	Kind        string    `json:"kind" enum:"course,teacher,resource"`
	ShortCode   string    `json:"short_code"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Subtitle    string    `json:"subtitle"`
	Score       float64   `json:"score"`
	Samples     int64     `json:"samples"`
	RefreshedAt time.Time `json:"refreshed_at"`
}

type PopularResponse struct {
	School string        `json:"school"`
	Kind   string        `json:"kind" enum:"course,teacher,resource"`
	Items  []PopularItem `json:"items" nullable:"false"`
}

type SearchHeatSettings struct {
	ViewWeight        float64   `json:"view_weight"`
	FavoriteWeight    float64   `json:"favorite_weight"`
	ReviewWeight      float64   `json:"review_weight"`
	InteractionWeight float64   `json:"interaction_weight"`
	WindowDays        int32     `json:"window_days"`
	MinSamples        int32     `json:"min_samples"`
	Revision          int32     `json:"revision"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type RecentCourse struct {
	CourseID    string    `json:"course_id" format:"uuid"`
	ShortCode   string    `json:"short_code"`
	CourseCode  string    `json:"course_code"`
	Name        string    `json:"name"`
	EnglishName string    `json:"english_name"`
	Credits     *float64  `json:"credits,omitempty"`
	School      string    `json:"school"`
	Department  string    `json:"department"`
	VisitedAt   time.Time `json:"visited_at"`
}

type VisitReceipt struct {
	CourseID string `json:"course_id" format:"uuid"`
}

func (a *routes) popularRoutes() {
	member := catalogContent(appcore.CachePrivateETag)
	adminRead := appcore.AdminPolicy(catalogManage, appcore.ScopeGlobal)
	adminRead.Cache = appcore.CachePrivateETag
	adminWrite := appcore.AdminPolicy(catalogManage, appcore.ScopeGlobal)

	appcore.Register(a.API, op("GET", schoolPath+"/search/popular", "listPopularSearch"), member, func(ctx context.Context, in *struct {
		SchoolPathInput
		Kind  string `query:"kind" enum:"course,teacher,resource" default:"course"`
		Limit int32  `query:"limit" default:"10" minimum:"1" maximum:"50"`
	}) (*output[PopularResponse], error) {
		exists, err := a.Queries().ActiveSchoolExists(ctx, in.School)
		if err != nil {
			return nil, catalogError(err)
		}
		if !exists {
			return nil, appcore.NotFound()
		}
		resp := PopularResponse{School: in.School, Kind: in.Kind, Items: []PopularItem{}}
		switch in.Kind {
		case "course":
			rows, err := a.Queries().ListPopularCourses(ctx, sqlc.ListPopularCoursesParams{School: in.School, PageSize: in.Limit})
			if err != nil {
				return nil, catalogError(err)
			}
			for _, r := range rows {
				resp.Items = append(resp.Items, PopularItem{
					ID: r.ID, Kind: "course", ShortCode: r.ShortCode, Code: r.Code, Name: r.Name,
					Subtitle: r.Subtitle, Score: r.Score, Samples: r.Samples, RefreshedAt: r.RefreshedAt.Time,
				})
			}
		case "teacher":
			rows, err := a.Queries().ListPopularTeachers(ctx, sqlc.ListPopularTeachersParams{School: in.School, PageSize: in.Limit})
			if err != nil {
				return nil, catalogError(err)
			}
			for _, r := range rows {
				resp.Items = append(resp.Items, PopularItem{
					ID: r.ID, Kind: "teacher", ShortCode: r.ShortCode, Code: r.Code, Name: r.Name,
					Subtitle: r.Subtitle, Score: r.Score, Samples: r.Samples, RefreshedAt: r.RefreshedAt.Time,
				})
			}
		case "resource":
			if prob := a.CheckEligibility(ctx, appcore.EligibilityInput{
				Action: "resources.discover", School: in.School, Principal: appcore.Current(ctx), Operation: "listPopularSearch",
			}); prob != nil {
				return nil, prob
			}
			rows, err := a.Queries().ListPopularResources(ctx, sqlc.ListPopularResourcesParams{School: in.School, PageSize: in.Limit})
			if err != nil {
				return nil, catalogError(err)
			}
			for _, r := range rows {
				resp.Items = append(resp.Items, PopularItem{
					ID: r.ID, Kind: "resource", ShortCode: r.ShortCode, Code: r.Code, Name: r.Name,
					Subtitle: r.Subtitle, Score: r.Score, Samples: r.Samples, RefreshedAt: r.RefreshedAt.Time,
				})
			}
		}
		return catalogOutput(resp, nil)
	})

	appcore.Register(a.API, op("GET", "/api/v1/admin/search/heat-weights", "getSearchHeatWeights"), adminRead, func(ctx context.Context, _ *struct{}) (*output[SearchHeatSettings], error) {
		row, err := a.Queries().GetHeatSettings(ctx)
		if err != nil {
			return nil, catalogError(err)
		}
		return catalogOutput(SearchHeatSettings{
			ViewWeight:        row.ViewWeight,
			FavoriteWeight:    row.FavoriteWeight,
			ReviewWeight:      row.ReviewWeight,
			InteractionWeight: row.InteractionWeight,
			WindowDays:        row.WindowDays,
			MinSamples:        row.MinSamples,
			Revision:          row.Revision,
			UpdatedAt:         row.UpdatedAt.Time,
		}, nil)
	})

	appcore.Register(a.API, op("PUT", "/api/v1/admin/search/heat-weights", "updateSearchHeatWeights"), adminWrite, func(ctx context.Context, in *struct {
		Body struct {
			appcore.ExpectedRevision
			appcore.ReasonInput
			ViewWeight        float64 `json:"view_weight" minimum:"0" maximum:"1000"`
			FavoriteWeight    float64 `json:"favorite_weight" minimum:"0" maximum:"1000"`
			ReviewWeight      float64 `json:"review_weight" minimum:"0" maximum:"1000"`
			InteractionWeight float64 `json:"interaction_weight" minimum:"0" maximum:"1000"`
			WindowDays        int32   `json:"window_days" minimum:"1" maximum:"366"`
			MinSamples        int32   `json:"min_samples" minimum:"1" maximum:"10000"`
		}
	}) (*output[SearchHeatSettings], error) {
		var out SearchHeatSettings
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			before, err := q.LockHeatSettings(ctx)
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, appcore.GlobalScope, in.Body.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if before.Revision != in.Body.Expected {
				return appcore.AuditEvent{}, appcore.Conflict()
			}
			row, err := q.UpdateHeatSettings(ctx, sqlc.UpdateHeatSettingsParams{
				ViewWeight:        in.Body.ViewWeight,
				FavoriteWeight:    in.Body.FavoriteWeight,
				ReviewWeight:      in.Body.ReviewWeight,
				InteractionWeight: in.Body.InteractionWeight,
				WindowDays:        in.Body.WindowDays,
				MinSamples:        in.Body.MinSamples,
				ActorID:           appcore.Current(ctx).ID,
				Expected:          in.Body.Expected,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return appcore.AuditEvent{}, appcore.Conflict()
			}
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if err := q.RefreshPopularRankings(ctx); err != nil {
				return appcore.AuditEvent{}, err
			}
			out = SearchHeatSettings{
				ViewWeight:        row.ViewWeight,
				FavoriteWeight:    row.FavoriteWeight,
				ReviewWeight:      row.ReviewWeight,
				InteractionWeight: row.InteractionWeight,
				WindowDays:        row.WindowDays,
				MinSamples:        row.MinSamples,
				Revision:          row.Revision,
				UpdatedAt:         row.UpdatedAt.Time,
			}
			return appcore.AuditEvent{
				Action: "search.heat_weights.update",
				Kind:   "search_heat_settings",
				Target: "singleton",
				Scope:  appcore.GlobalScope,
				Before: before,
				After:  out,
			}, nil
		})
		return catalogOutput(out, err)
	})
}

func (a *routes) recentCourseRoutes() {
	private := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.None, Consent: appcore.Required}

	appcore.Register(a.API, op("DELETE", "/api/v1/me/recent-courses", "clearRecentCourses"), private, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		uid := appcore.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
				return err
			}
			return sqlc.New(tx).DeleteUserRecentCourses(ctx, uid)
		})
		return &struct{}{}, catalogError(err)
	})
	appcore.Register(a.API, op("GET", "/api/v1/me/recent-courses", "listRecentCourses"), private, func(ctx context.Context, in *struct {
		School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"50"`
	}) (*output[[]RecentCourse], error) {
		principal := appcore.Current(ctx)
		var candidateSchools []string
		if in.School != "" {
			candidateSchools = []string{in.School}
		} else {
			var err error
			candidateSchools, err = a.Queries().ListUserRecentCourseSchools(ctx, principal.ID)
			if err != nil {
				return nil, catalogError(err)
			}
		}
		allowedSchools := make([]string, 0, len(candidateSchools))
		for _, slug := range candidateSchools {
			dec, err := a.EvaluateEligibility(ctx, appcore.EligibilityInput{
				Action: "content.enter", School: slug, Principal: principal, Operation: "listRecentCourses",
			})
			if err != nil {
				return nil, appcore.TransientError(ctx, "eligibility", err)
			}
			if dec.Allowed {
				allowedSchools = append(allowedSchools, slug)
			}
		}
		if len(allowedSchools) == 0 {
			return catalogOutput([]RecentCourse{}, nil)
		}
		rows, err := a.Queries().ListRecentCourses(ctx, sqlc.ListRecentCoursesParams{
			Uid:      principal.ID,
			Schools:  allowedSchools,
			PageSize: in.Limit,
		})
		if err != nil {
			return nil, catalogError(err)
		}
		items := make([]RecentCourse, 0, len(rows))
		for _, r := range rows {
			item := RecentCourse{
				CourseID:    r.CourseID,
				ShortCode:   r.ShortCode,
				CourseCode:  r.CourseCode,
				Name:        r.Name,
				EnglishName: r.EnglishName,
				School:      r.School,
				Department:  r.Department,
				VisitedAt:   r.VisitedAt.Time,
			}
			if r.Credits.Valid {
				if fv, ferr := r.Credits.Float64Value(); ferr == nil && fv.Valid {
					v := fv.Float64
					item.Credits = &v
				}
			}
			items = append(items, item)
		}
		return catalogOutput(items, nil)
	})

	appcore.Register(a.API, op("POST", schoolPath+"/courses/{short_code}/visit", "recordCourseVisit"), catalogContent(appcore.CacheNoStore), func(ctx context.Context, in *struct {
		SchoolPathInput
		Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
		Key  string `header:"Idempotency-Key" minLength:"8" maxLength:"128"`
	}) (*output[VisitReceipt], error) {
		uid := appcore.Current(ctx).ID
		params := sqlc.RecordCourseVisitParams{Uid: uid, School: in.School, ShortCode: in.Code}
		record := func(tx pgx.Tx) (VisitReceipt, error) {
			id, err := sqlc.New(tx).RecordCourseVisit(ctx, params)
			return VisitReceipt{CourseID: id}, err
		}
		if in.Key != "" {
			opt := appcore.UserReplay(ctx, appcore.ReplayOptions{
				Pool: a.Pool(), Scope: "course.visit:" + uid + ":" + in.School + ":" + in.Code,
				Key: in.Key, Request: params,
			}, appcore.UserActiveOnly)
			return catalogOutput(appcore.RunAuthorized(ctx, opt, record))
		}
		var receipt VisitReceipt
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
				return err
			}
			var err error
			receipt, err = record(tx)
			return err
		})
		return catalogOutput(receipt, err)
	})
}

type refreshPopularityArgs struct{}

func (refreshPopularityArgs) Kind() string { return "refresh_search_popularity" }

type refreshPopularityWorker struct {
	river.WorkerDefaults[refreshPopularityArgs]
	pool *pgxpool.Pool
}

func (w *refreshPopularityWorker) Work(ctx context.Context, _ *river.Job[refreshPopularityArgs]) error {
	q := sqlc.New(w.pool)
	if err := q.RefreshPopularRankings(ctx); err != nil {
		return err
	}
	return appcore.PurgeBatches(ctx, q.PruneOldDailyActivity)
}

type pruneRecentCoursesArgs struct{}

func (pruneRecentCoursesArgs) Kind() string { return "prune_recent_courses" }

type pruneRecentCoursesWorker struct {
	river.WorkerDefaults[pruneRecentCoursesArgs]
	pool *pgxpool.Pool
}

func (w *pruneRecentCoursesWorker) Work(ctx context.Context, _ *river.Job[pruneRecentCoursesArgs]) error {
	return appcore.PurgeBatches(ctx, sqlc.New(w.pool).PruneRecentCourses)
}

func (*SearchExtension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	river.AddWorker(w, &refreshPopularityWorker{pool: pool})
	river.AddWorker(w, &pruneRecentCoursesWorker{pool: pool})
	return nil
}

func (*SearchExtension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(15*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return refreshPopularityArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: 15 * time.Minute}}
		}, nil),
		river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return pruneRecentCoursesArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: 24 * time.Hour}}
		}, nil),
	}, nil
}
