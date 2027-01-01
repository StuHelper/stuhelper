package catalog

import (
	"context"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

var mySchedule = appcore.BoolSpec("catalog.my_schedule_enabled", true, false)

func (*Extension) RegisterPolicies(r *appcore.Registry) { r.Add(mySchedule) }

// Resolve the school list in a single batch. A school-specific false overrides a global true.
type schoolSchedules map[string]bool

func (s schoolSchedules) enabled(school string) bool {
	if enabled, ok := s[school]; ok {
		return enabled
	}
	return s[""]
}

func schedulePolicies(ctx context.Context, q *sqlc.Queries, school string) (schoolSchedules, error) {
	rows, err := q.CatalogPolicyValues(ctx, sqlc.CatalogPolicyValuesParams{School: school, Key: mySchedule.Describe().Key})
	if err != nil {
		return nil, err
	}
	values := schoolSchedules{}
	for _, row := range rows {
		settings, err := appcore.ResolvePolicies([]sqlc.SettingsRow{{Key: mySchedule.Describe().Key, ScopeSchool: row.ScopeSchool, Value: row.Value}}, row.ScopeSchool, []appcore.Definition{mySchedule})
		if err != nil {
			return nil, err
		}
		values[row.ScopeSchool], _ = appcore.PolicyValue(settings, mySchedule)
	}
	return values, nil
}

func requireSchedule(ctx context.Context, q *sqlc.Queries, school string) error {
	if school == "" {
		return appcore.NotFound()
	}
	values, err := schedulePolicies(ctx, q, school)
	if err != nil {
		return err
	}
	if !values.enabled(school) {
		return appcore.NotFound()
	}
	return nil
}

type scheduleAccess struct {
	user, school, schoolID, term string
	sync                         appcore.EnrollmentSyncResult
	authorized                   bool
}

// Check the school gate before eligibility, school-specific guards or external reads.
func prepareScheduleAccess(ctx context.Context, q *sqlc.Queries, uid, school, term string) (scheduleAccess, error) {
	if err := requireSchedule(ctx, q, school); err != nil {
		return scheduleAccess{}, err
	}
	sid, err := q.GetActiveSchoolIDBySlug(ctx, school)
	if err != nil {
		return scheduleAccess{}, err
	}
	return scheduleAccess{user: uid, school: school, schoolID: sid, term: term}, nil
}

// Fetch before taking user and school locks. Retained snapshots never authorize display.
func (s *scheduleAccess) fetch(ctx context.Context, a *appcore.API) {
	res, ok, err := a.FetchAcademicEnrollments(ctx, s.user, s.schoolID, s.term)
	s.sync, s.authorized = res, ok && err == nil && res.Authorized
}

func (s scheduleAccess) currentIDs(ctx context.Context, tx pgx.Tx, upcoming bool) ([]string, error) {
	q := sqlc.New(tx)
	if err := appcore.LockUserInTx(ctx, tx, s.user, appcore.UserAllowClosing); err != nil {
		return nil, err
	}
	if _, err := q.LockSchoolShare(ctx, s.school); err != nil {
		return nil, err
	}
	if err := requireSchedule(ctx, q, s.school); err != nil {
		return nil, err
	}
	filter := sqlc.CurrentEnrollmentIDsParams{Uid: s.user, Sid: s.schoolID, Upcoming: upcoming}
	if s.authorized {
		stats, err := appcore.SyncUserEnrollments(ctx, tx, s.user, s.schoolID, s.sync)
		if err != nil {
			return nil, err
		}
		if stats.Superseded || stats.Upserted != len(s.sync.Items) {
			return nil, appcore.Conflict()
		}
		filter.Provider, filter.Revision = strings.TrimSpace(s.sync.SourceID), s.sync.SourceRevision
		for _, item := range s.sync.Items {
			filter.Refs = append(filter.Refs, strings.TrimSpace(item.ExternalRef))
		}
	}
	return q.CurrentEnrollmentIDs(ctx, filter)
}

func (s scheduleAccess) schedule(ctx context.Context, tx pgx.Tx, upcoming bool) (ScheduleResponse, error) {
	ids, err := s.currentIDs(ctx, tx, upcoming)
	if err != nil {
		return ScheduleResponse{}, err
	}
	return loadScheduleForUser(ctx, sqlc.New(tx), s.user, s.school, s.term, ids)
}

func (a *routes) memberSchedule(ctx context.Context, school, term, operation string) (ScheduleResponse, error) {
	var out ScheduleResponse
	access, err := prepareScheduleAccess(ctx, a.Queries(), appcore.Current(ctx).ID, school, term)
	if err != nil {
		return out, err
	}
	if prob := a.CheckGuardScope(ctx, operation, school); prob != nil {
		return out, prob
	}
	access.fetch(ctx, a.API)
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		var err error
		out, err = access.schedule(ctx, tx, false)
		return err
	})
	return out, err
}
