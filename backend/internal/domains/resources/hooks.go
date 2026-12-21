package resources

import (
	"context"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

func (*Extension) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	// Only the mandatory course determines a resource's campus.
	if p.Kind == "teacher" {
		if p.Source == p.Target {
			return nil
		}
		_, err := tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id FROM core.resources WHERE teacher_id=$1 AND school_id=$3 ORDER BY id FOR UPDATE
), moved AS (
 UPDATE core.resources r SET teacher_id=$2,updated_at=now(),revision=r.revision+1
 WHERE r.id=ANY(ARRAY(SELECT id FROM locked)) RETURNING r.id,r.revision)
 UPDATE platform.moderation_tasks t SET revision=t.revision+1,target_revision=m.revision,updated_at=now()
 FROM moved m WHERE t.module='resources' AND t.target_id=m.id AND t.state='waiting'`, p.Source, p.Target, p.Sid)
		return err
	}
	if p.Kind != "course" {
		return nil
	}
	if p.Source != p.Target {
		var total int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM core.resource_directories WHERE course_id IN ($1,$2)", p.Source, p.Target).Scan(&total); err != nil {
			return err
		}
		if total > 500 {
			return app.Invalid()
		}
		if _, err := tx.Exec(ctx, "UPDATE core.resource_directories SET course_id=$2,revision=revision+1,updated_at=now() WHERE course_id=$1", p.Source, p.Target); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id FROM core.resources WHERE course_id=$1 AND school_id=$4 ORDER BY id FOR UPDATE
), moved AS (
 UPDATE core.resources r SET course_id=$2,campus_id=nullif($3,'')::uuid,updated_at=now(),revision=r.revision+1
 WHERE r.id=ANY(ARRAY(SELECT id FROM locked)) RETURNING r.id,r.campus_id,r.revision)
 UPDATE platform.moderation_tasks t SET campus_id=m.campus_id,revision=t.revision+1,target_revision=m.revision,updated_at=now() FROM moved m WHERE t.module='resources' AND t.target_id=m.id AND t.state='waiting'`, p.Source, p.Target, p.Campus, p.Sid)
	return err
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	// Published resources may also have a waiting deletion request or appeal.
	// Lock their targets too, but only remove unpublished versions.
	rows, err := tx.Query(ctx, `WITH locked AS MATERIALIZED (
 SELECT id,pending_version_id,active_version_id FROM core.resources WHERE uploader_id=$1 ORDER BY id FOR UPDATE
)
 SELECT r.id::text FROM locked r WHERE r.pending_version_id IS NOT NULL OR r.active_version_id IS NULL
 OR EXISTS (SELECT FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state='rejected')`, uid)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = removeDraft(ctx, tx, id); err != nil {
			return err
		}
		if err = failPending(ctx, tx, id, ""); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE platform.moderation_tasks t SET state='failed',revision=t.revision+1,updated_at=now() FROM core.resources r WHERE r.uploader_id=$1 AND r.id=t.target_id AND t.module='resources' AND t.state='waiting' AND t.content_kind IN ('resource_delete_request','resource_appeal')`, uid); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "DELETE FROM core.resource_packages WHERE owner_id=$1", uid)
	return err
}

type expire struct{}

func (expire) Kind() string { return "expire_resource_packages" }

type reaper struct {
	river.WorkerDefaults[expire]
	p *pgxpool.Pool
}

func (w *reaper) Work(ctx context.Context, _ *river.Job[expire]) error {
	return app.PurgeBatches(ctx, w.p, `DELETE FROM core.resource_packages WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM core.resource_packages WHERE expires_at<=now() ORDER BY expires_at LIMIT 1000))`)
}
func (*Extension) RegisterWorkers(w *river.Workers, p *pgxpool.Pool) error {
	river.AddWorker(w, &reaper{p: p})
	return nil
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expire{}, nil }, nil)}, nil
}
