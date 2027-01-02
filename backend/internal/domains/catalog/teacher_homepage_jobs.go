package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
	_ "time/tzdata"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const homepageRefreshTimeout = 30 * time.Minute

type RunTeacherHomepageRefreshArgs struct {
	RunID string `json:"run_id"`
}

func (RunTeacherHomepageRefreshArgs) Kind() string { return "run_teacher_homepage_refresh" }

type tickTeacherHomepageRefreshArgs struct{}

func (tickTeacherHomepageRefreshArgs) Kind() string { return "tick_teacher_homepage_refresh" }

type pruneTeacherHomepageRefreshRunsArgs struct{}

func (pruneTeacherHomepageRefreshRunsArgs) Kind() string {
	return "prune_teacher_homepage_refresh_runs"
}

type runTeacherHomepageRefreshWorker struct {
	river.WorkerDefaults[RunTeacherHomepageRefreshArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func (*runTeacherHomepageRefreshWorker) Timeout(*river.Job[RunTeacherHomepageRefreshArgs]) time.Duration {
	return homepageRefreshTimeout + time.Minute
}

func (w *runTeacherHomepageRefreshWorker) Work(ctx context.Context, job *river.Job[RunTeacherHomepageRefreshArgs]) error {
	return w.ext.executeHomepageRefreshRun(ctx, w.pool, job.Args.RunID)
}

type tickTeacherHomepageRefreshWorker struct {
	river.WorkerDefaults[tickTeacherHomepageRefreshArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func (w *tickTeacherHomepageRefreshWorker) Work(ctx context.Context, _ *river.Job[tickTeacherHomepageRefreshArgs]) error {
	return w.ext.tickHomepageRefreshSchedules(ctx, w.pool, time.Now().UTC())
}

type pruneTeacherHomepageRefreshRunsWorker struct {
	river.WorkerDefaults[pruneTeacherHomepageRefreshRunsArgs]
	pool *pgxpool.Pool
}

func (w *pruneTeacherHomepageRefreshRunsWorker) Work(ctx context.Context, _ *river.Job[pruneTeacherHomepageRefreshRunsArgs]) error {
	return appcore.PurgeBatches(ctx, sqlc.New(w.pool).PruneOldHomepageRefreshRuns)
}

func (e *Extension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	river.AddWorker(w, &directoryWorker{pool: pool})
	river.AddWorker(w, &runTeacherHomepageRefreshWorker{ext: e, pool: pool})
	river.AddWorker(w, &tickTeacherHomepageRefreshWorker{ext: e, pool: pool})
	river.AddWorker(w, &pruneTeacherHomepageRefreshRunsWorker{pool: pool})
	return nil
}

func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(5*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return tickTeacherHomepageRefreshArgs{}, &river.InsertOpts{
				Queue:      "catalog",
				UniqueOpts: river.UniqueOpts{ByPeriod: 5 * time.Minute},
			}
		}, nil),
		river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return pruneTeacherHomepageRefreshRunsArgs{}, &river.InsertOpts{
				Queue:      "catalog",
				UniqueOpts: river.UniqueOpts{ByPeriod: 24 * time.Hour},
			}
		}, nil),
	}, map[string]river.QueueConfig{
		"catalog": {MaxWorkers: 1},
	}
}

func (e *Extension) executeHomepageRefreshRun(ctx context.Context, pool *pgxpool.Pool, runID string) error {
	q := sqlc.New(pool)
	run, err := q.StartTeacherHomepageRefreshRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	started := time.Now()
	finish := func(status, failureReason string, reqCount int64, sitesFetched, matched, unmatched int32, diag map[string]any) error {
		if diag == nil {
			diag = map[string]any{}
		}
		diagBytes, _ := json.Marshal(diag)
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if status != "succeeded" && run.DeadlineAt.Valid && !time.Now().Before(run.DeadlineAt.Time) {
			status, failureReason = "timed_out", "timeout"
		}
		return q.FinishTeacherHomepageRefreshRun(finishCtx, sqlc.FinishTeacherHomepageRefreshRunParams{
			ID:             run.ID,
			Status:         status,
			DurationMs:     time.Since(started).Milliseconds(),
			RequestsCount:  reqCount,
			SitesFetched:   sitesFetched,
			MatchedCount:   matched,
			UnmatchedCount: unmatched,
			FailureReason:  failureReason,
			Diagnostic:     diagBytes,
		})
	}

	if e.api == nil {
		return finish("failed", "dependency_unavailable", 0, 0, 0, 0, nil)
	}
	slug, err := q.GetSchoolSlugByID(ctx, run.SchoolID)
	if err != nil {
		return finish("failed", "dependency_unavailable", 0, 0, 0, 0, nil)
	}
	al, err := loadSchoolAllowlist(ctx, q, run.SchoolID)
	if err != nil {
		return finish("failed", "dependency_unavailable", 0, 0, 0, 0, nil)
	}

	var targetSites []sqlc.ListTeacherHomepageSitesRow
	if run.SiteID != "" {
		st, serr := q.GetTeacherHomepageSite(ctx, sqlc.GetTeacherHomepageSiteParams{
			SchoolID: run.SchoolID,
			ID:       run.SiteID,
		})
		if serr != nil {
			return finish("failed", "invalid_snapshot", 0, 0, 0, 0, nil)
		}
		if st.Enabled {
			targetSites = append(targetSites, sqlc.ListTeacherHomepageSitesRow(st))
		}
	} else {
		allSites, serr := q.ListTeacherHomepageSites(ctx, run.SchoolID)
		if serr != nil {
			return finish("failed", "dependency_unavailable", 0, 0, 0, 0, nil)
		}
		for _, st := range allSites {
			if st.Enabled {
				targetSites = append(targetSites, st)
			}
		}
	}

	if len(targetSites) == 0 {
		return finish("failed", "no_scraper_registered", 0, 0, 0, 0, map[string]any{"reason": "no_enabled_sites"})
	}

	runCtx := ctx
	if run.DeadlineAt.Valid {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithDeadline(ctx, run.DeadlineAt.Time)
		defer cancel()
	}

	var totalReq int64
	var totalSites, totalMatched, totalUnmatched int32
	for _, st := range targetSites {
		scraper := e.api.TeacherHomepageScraper(st.AdapterKey)
		if scraper == nil {
			return finish("failed", "no_scraper_registered", totalReq, totalSites, totalMatched, totalUnmatched, map[string]any{
				"site_code":   st.Code,
				"adapter_key": st.AdapterKey,
			})
		}
		scrapeRes, serr := scraper.ScrapeTeacherHomepageSite(runCtx, appcore.TeacherHomepageScrapeRequest{
			RunID:          run.ID,
			SchoolID:       run.SchoolID,
			SchoolSlug:     slug,
			SiteID:         st.ID,
			SiteCode:       st.Code,
			BaseURL:        st.BaseUrl,
			AdapterKey:     st.AdapterKey,
			Mode:           run.Mode,
			AllowedDomains: al.AllowedDomains,
			ExcludedPhotos: al.ExcludedPhotoSHA256s,
		})
		totalReq += scrapeRes.RequestsCount
		if serr != nil {
			reason := "crawl_failed"
			if errors.Is(serr, context.DeadlineExceeded) {
				return finish("timed_out", "timeout", totalReq, totalSites, totalMatched, totalUnmatched, map[string]any{"site_code": st.Code})
			}
			return finish("failed", reason, totalReq, totalSites, totalMatched, totalUnmatched, map[string]any{"site_code": st.Code})
		}
		stats, uerr := e.upsertTeacherHomepageSnapshot(runCtx, e.api, appcore.TeacherHomepageSnapshotInput{
			SchoolID: run.SchoolID,
			SiteID:   st.ID,
			Result:   scrapeRes,
		})
		if uerr != nil {
			reason := "invalid_snapshot"
			if errors.Is(uerr, ErrConflict) {
				reason = "import_conflict"
			}
			return finish("failed", reason, totalReq, totalSites, totalMatched, totalUnmatched, map[string]any{"site_code": st.Code})
		}
		totalSites += stats.SitesFetched
		totalMatched += stats.MatchedCount
		totalUnmatched += stats.UnmatchedCount
	}
	return finish("succeeded", "", totalReq, totalSites, totalMatched, totalUnmatched, nil)
}

func (e *Extension) tickHomepageRefreshSchedules(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	q := sqlc.New(pool)
	if _, err := q.TimeoutExpiredHomepageRefreshRuns(ctx); err != nil {
		return err
	}
	if e.api == nil || e.api.River() == nil {
		return nil
	}
	sites, err := q.ListScheduledTeacherHomepageSites(ctx)
	if err != nil {
		return err
	}
	for _, st := range sites {
		loc, lerr := time.LoadLocation(st.ScheduleTimezone)
		if lerr != nil {
			continue
		}
		local := now.In(loc)
		if !slices.Contains(st.ScheduleDays, int16(local.Day())) {
			continue
		}
		start := time.Date(local.Year(), local.Month(), local.Day(), int(st.ScheduleStartMinute)/60, int(st.ScheduleStartMinute)%60, 0, 0, loc)
		end := start.Add(time.Duration(st.ScheduleWindowMinutes) * time.Minute)
		if !start.After(st.UpdatedAt.Time) || now.Before(start) || !now.Before(end) {
			continue
		}
		used, herr := q.HasScheduledRefreshRunSince(ctx, sqlc.HasScheduledRefreshRunSinceParams{
			SchoolID: st.SchoolID,
			SiteID:   st.ID,
			Since:    pgtype.Timestamptz{Time: start.UTC(), Valid: true},
		})
		if herr != nil || used {
			continue
		}
		_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			tq := sqlc.New(tx)
			created, cerr := tq.CreateTeacherHomepageRefreshRun(ctx, sqlc.CreateTeacherHomepageRefreshRunParams{
				SchoolID:   st.SchoolID,
				SiteID:     st.ID,
				Mode:       "incremental",
				Trigger:    "scheduled",
				DeadlineAt: pgtype.Timestamptz{Time: now.Add(homepageRefreshTimeout), Valid: true},
			})
			var pgErr *pgconn.PgError
			if errors.As(cerr, &pgErr) && pgErr.Code == "23505" {
				return nil
			}
			if cerr != nil {
				return cerr
			}
			inserted, jerr := e.api.River().InsertTx(ctx, tx, RunTeacherHomepageRefreshArgs{RunID: created.ID}, &river.InsertOpts{
				Queue:       "catalog",
				MaxAttempts: 1,
			})
			if jerr != nil {
				return jerr
			}
			return tq.SetTeacherHomepageRefreshRunJobID(ctx, sqlc.SetTeacherHomepageRefreshRunJobIDParams{
				ID:    created.ID,
				JobID: inserted.Job.ID,
			})
		})
	}
	return nil
}
