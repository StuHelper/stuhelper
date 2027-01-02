package catalog

import (
	"context"
	"errors"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/pkg/directory"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"time"
)

type rebuildArgs struct {
	SchoolID string `json:"school_id"`
	Edition  int64  `json:"edition"`
}

func (rebuildArgs) Kind() string { return "catalog.rebuild_directory" }

type directoryWorker struct {
	river.WorkerDefaults[rebuildArgs]
	pool *pgxpool.Pool
}

func (*directoryWorker) Timeout(*river.Job[rebuildArgs]) time.Duration { return 10 * time.Minute }
func (w *directoryWorker) Work(ctx context.Context, job *river.Job[rebuildArgs]) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if err := sqlc.New(tx).LockDirectoryBuilder(ctx, job.Args.SchoolID); err != nil {
			return err
		}
		s, err := directory.Read(ctx, tx, job.Args.SchoolID)
		if err != nil || s.Policy.Mode != "governed" || s.Active != job.Args.Edition {
			return err
		}
		_, err = directory.Publish(ctx, tx, job.Args.SchoolID, s.Revision, nil, false)
		return err
	})
}

// Share the builder lock only at enqueue. A writer racing a build queues the
// successor edition even if River still considers the previous job running.
func requestDirectory(ctx context.Context, api *appcore.API, tx pgx.Tx, school string) error {
	var args rebuildArgs
	q := sqlc.New(tx)
	var err error
	args.SchoolID, err = q.GovernedSchool(ctx, school)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = q.LockDirectoryBuilder(ctx, args.SchoolID); err != nil {
		return err
	}
	if args.Edition, err = q.CurrentEdition(ctx, args.SchoolID); err != nil {
		return err
	}
	_, err = api.River().InsertTx(ctx, tx, args, &river.InsertOpts{Queue: "catalog", UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled, rivertype.JobStateRetryable,
	}}})
	return err
}

type directoryAction struct {
	appcore.ReasonInput
	Action   string            `json:"action" enum:"publish,rebuild,rollback"`
	Expected int64             `json:"expected_revision" minimum:"0"`
	Policy   *directory.Policy `json:"policy,omitempty"`
}
type addressInput struct {
	SchoolPathInput
	Kind      string `path:"kind" enum:"course,teacher,resource"`
	Namespace string `path:"namespace" enum:"address,reference"`
	Address   string `path:"address" maxLength:"256"`
}
type addressTarget struct {
	ShortCode string `json:"short_code"`
}

func (a *routes) directoryRoutes(member appcore.RoutePolicy) {
	appcore.Register(a.API, op("GET", adminSchoolPath+"/catalog/imports", "listCatalogImports"), appcore.AdminPolicy(catalogRead, appcore.ScopeScoped), func(ctx context.Context, in *SchoolPathInput) (*output[CatalogImports], error) {
		rows, err := a.Queries().CatalogImportHistory(ctx, in.School)
		if err != nil {
			return nil, err
		}
		result := CatalogImports{Items: []CatalogImport{}}
		for _, r := range rows {
			item := CatalogImport{Run: r.RunID, Group: r.SourceGroup, Coverage: r.Coverage, Status: r.Status, Edition: r.Edition, Courses: r.CourseCount, Teachers: r.TeacherCount, Classes: r.ClassCount, Rosters: r.RosterCount, Enrollments: r.EnrollmentCount, Started: r.StartedAt.Time, Error: r.ErrorCode}
			for _, t := range r.SourceTimes {
				item.Times = append(item.Times, t.Time)
			}
			result.Items = append(result.Items, item)
		}
		return &output[CatalogImports]{Body: result}, nil
	})
	const path = adminSchoolPath + "/catalog/directory"
	appcore.Register(a.API, op("GET", path, "getDirectoryPolicy"), appcore.AdminPolicy(catalogManage, appcore.ScopeScoped), func(ctx context.Context, in *SchoolPathInput) (*output[directory.State], error) {
		sid, err := a.Queries().DirectorySchool(ctx, in.School)
		if err != nil {
			return nil, catalogError(err)
		}
		return catalogOutput(directory.Read(ctx, a.Pool(), sid))
	})
	appcore.Register(a.API, op("POST", path, "publishDirectory"), appcore.AdminPolicy(catalogManage, appcore.ScopeScoped), func(ctx context.Context, in *createInput[directoryAction]) (*output[directory.State], error) {
		b := in.Body
		if (b.Action == "publish") != (b.Policy != nil) {
			return nil, appcore.Invalid()
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		return writeCatalog(ctx, catalogWrite{api: a, school: in.School, kind: "directory", action: b.Action, key: in.Key, reason: b.Reason, request: b, authorize: func(w *Writer) error { return w.allows("") }}, func(w *catalogTx) (directory.State, error) {
			w.target = w.school.ID
			before, err := directory.Read(ctx, w.tx, w.target)
			if err != nil {
				return before, err
			}
			w.before = before
			if before.Revision == 0 && b.Policy == nil {
				return before, ErrInvalid
			}
			result, err := directory.Publish(ctx, w.tx, w.target, b.Expected, b.Policy, b.Action == "rollback")
			if errors.Is(err, directory.ErrPolicy) {
				err = ErrInvalid
			}
			if errors.Is(err, directory.ErrStale) {
				err = ErrConflict
			}
			return result, err
		})
	})
	appcore.Register(a.API, op("GET", schoolPath+"/catalog/addresses/{kind}/{namespace}/{address}", "resolveCatalogAddress"), member, func(ctx context.Context, in *addressInput) (*output[addressTarget], error) {
		var r addressTarget
		var err error
		r.ShortCode, err = a.Queries().ResolveDirectoryAddress(ctx, sqlc.ResolveDirectoryAddressParams{School: in.School, Kind: in.Kind, Namespace: in.Namespace, Address: in.Address})
		return catalogOutput(r, err)
	})
}

type CatalogImports struct {
	Items []CatalogImport `json:"items" nullable:"false"`
}
type CatalogImport struct {
	Run         string      `json:"run_id"`
	Group       int16       `json:"source_group"`
	Coverage    []int32     `json:"coverage" nullable:"false"`
	Times       []time.Time `json:"source_times" nullable:"false"`
	Status      string      `json:"status" enum:"staged,published,failed"`
	Edition     string      `json:"edition"`
	Courses     int32       `json:"courses"`
	Teachers    int32       `json:"teachers"`
	Classes     int32       `json:"classes"`
	Rosters     int32       `json:"rosters"`
	Enrollments int32       `json:"enrollments"`
	Started     time.Time   `json:"started_at"`
	Error       string      `json:"error_code"`
}
