package resources

import (
	"context"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/pdfpreview"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
)

func (*Extension) Lifecycle(lc fx.Lifecycle) {
	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		pdfpreview.Warm()
		return nil
	}})
}

func (*Extension) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	q := sqlc.New(tx)
	// Lock the entire move before entering the reviews domain. The school
	// lock prevents new references until the move and task phase finish.
	var err error
	switch p.Kind {
	case "teacher":
		if p.Source == p.Target {
			return nil
		}
		err = q.LockTeacherResources(ctx, sqlc.LockTeacherResourcesParams{Source: p.Source, Sid: p.Sid})
	case "course":
		err = q.LockCourseResources(ctx, sqlc.LockCourseResourcesParams{Source: p.Source, Sid: p.Sid})
	default:
		return nil
	}
	if err != nil {
		return err
	}
	if p.Kind == "course" && p.Source != p.Target {
		total, err := q.CountMergedDirectories(ctx, sqlc.CountMergedDirectoriesParams{Source: p.Source, Target: p.Target})
		if err != nil {
			return err
		}
		if total > 500 {
			return app.Invalid()
		}
		if err := q.MoveResourceDirectories(ctx, sqlc.MoveResourceDirectoriesParams{Target: p.Target, Source: p.Source}); err != nil {
			return err
		}
	}
	return moderation.UpdateTasks(tx, func() error {
		// Only the mandatory course determines a resource's campus.
		if p.Kind == "teacher" {
			return q.MoveTeacherResources(ctx, sqlc.MoveTeacherResourcesParams{
				Target: p.Target,
				Source: p.Source,
				Sid:    p.Sid,
			})
		}
		return q.MoveCourseResources(ctx, sqlc.MoveCourseResourcesParams{
			Target: p.Target,
			Campus: p.Campus,
			Source: p.Source,
			Sid:    p.Sid,
		})
	})
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	// Lock all user resources first so unpublished-version selection sees a fresh
	// snapshot after any concurrent moderation decision commits.
	if err := q.LockUserResources(ctx, uid); err != nil {
		return err
	}
	ids, err := q.UserUnpublishedResources(ctx, uid)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = removeDraft(ctx, tx, id); err != nil {
			return err
		}
	}
	if err = q.DeleteUserPackages(ctx, uid); err != nil {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.CloseResourceTasks(ctx, uid)
	})
}

type expire struct{}

func (expire) Kind() string { return "expire_resource_packages" }

type reaper struct {
	river.WorkerDefaults[expire]
	p *pgxpool.Pool
}

func (w *reaper) Work(ctx context.Context, _ *river.Job[expire]) error {
	return app.PurgeBatches(ctx, sqlc.New(w.p).ExpireResourcePackages)
}
func (*Extension) RegisterWorkers(w *river.Workers, p *pgxpool.Pool) error {
	river.AddWorker(w, &reaper{p: p})
	return nil
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expire{}, nil }, nil)}, nil
}
