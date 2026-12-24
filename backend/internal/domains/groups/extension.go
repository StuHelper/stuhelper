package groups

import (
	"context"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const (
	schoolPath = "/api/v1/schools/{school}/groups"
	basePath   = "/api/v1/groups"
	adminPath  = "/api/v1/admin/groups"
	moderate   = "groups.moderate"

	maxCreatedGroupsPerUser = 10
	maxActiveInvitesPerGrp  = 20
)

var (
	enabledSpec = app.BoolSpec("groups.enabled", true, true)
	modeSpec    = app.StringSpec("groups.default_moderation_mode", true, "published", "published", "pending")
)

var (
	readPolicy         = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.Protected, Consent: app.Required}
	readDeferred       = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.Protected, Consent: app.Required, DeferredSchoolScope: true}
	privatePolicy      = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
	privateDeferred    = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required, DeferredSchoolScope: true}
	writePolicy        = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}
	writeDeferred      = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required, DeferredSchoolScope: true}
)

type Extension struct {
	api *app.API
}

func (*Extension) Capability() string { return "groups" }

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.Add(enabledSpec)
	r.Add(modeSpec)
}

func (e *Extension) Register(a *app.API) {
	e.api = a
	e.registerReads(a)
	e.registerWrites(a)
	e.registerAdmin(a)
}

func op(method, path, id string) app.Operation {
	return app.Operation{Method: method, Path: path, OperationID: id}
}

func groupScope(school, campus, groupID string) app.Scope {
	return app.Scope{
		School:  app.Dimension(school),
		Campus:  app.Dimension(campus),
		Module:  "groups",
		GroupID: app.Dimension(groupID),
	}
}

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

type SchoolPath struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

type ShortCodePath struct {
	Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
}

type Mutation struct {
	Key string `header:"Idempotency-Key" required:"true"`
}

type Group struct {
	ID             string    `json:"id" format:"uuid"`
	ShortCode      string    `json:"short_code"`
	School         string    `json:"school"`
	Campus         string    `json:"campus,omitempty"`
	Kind           string    `json:"kind" enum:"study,club,course,project,interest"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	Tags           []string  `json:"tags" nullable:"false"`
	JoinMode       string    `json:"join_mode" enum:"open,approval,invite_only"`
	Visibility     string    `json:"visibility" enum:"school,members_only"`
	MemberLimit    int32     `json:"member_limit"`
	MemberCount    int32     `json:"member_count"`
	State          string    `json:"state" enum:"pending,published,hidden,archived,removed"`
	DecisionReason string    `json:"decision_reason,omitempty"`
	Revision       int32     `json:"revision"`
	MyRole         string    `json:"my_role,omitempty" enum:"owner,admin,member,"`
	Mine           bool      `json:"mine,omitempty"`
	MyRequestState string    `json:"my_request_state,omitempty" enum:"pending,"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type GroupPage struct {
	Items      []Group `json:"items" nullable:"false"`
	NextCursor string  `json:"next_cursor,omitempty"`
}

type GroupReceipt struct {
	ID       string `json:"id" format:"uuid"`
	Code     string `json:"short_code"`
	State    string `json:"state"`
	Revision int32  `json:"revision"`
	Task     string `json:"task_id,omitempty"`
}

type GroupMember struct {
	UserID      string    `json:"user_id" format:"uuid"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Role        string    `json:"role" enum:"owner,admin,member"`
	JoinedAt    time.Time `json:"joined_at"`
}

type GroupMemberPage struct {
	Items      []GroupMember `json:"items" nullable:"false"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type GroupJoinRequest struct {
	ID          string    `json:"id" format:"uuid"`
	ApplicantID string    `json:"applicant_id" format:"uuid"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Message     string    `json:"message"`
	State       string    `json:"state" enum:"pending,approved,rejected,canceled"`
	ReviewNote  string    `json:"review_note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type GroupJoinRequestPage struct {
	Items      []GroupJoinRequest `json:"items" nullable:"false"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type GroupInvite struct {
	ID         string     `json:"id" format:"uuid"`
	CodePrefix string     `json:"code_prefix"`
	Code       string     `json:"code,omitempty"`
	MaxUses    int32      `json:"max_uses"`
	UsedCount  int32      `json:"used_count"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type GroupAnnouncement struct {
	ID                string    `json:"id" format:"uuid"`
	AuthorID          string    `json:"author_id" format:"uuid"`
	AuthorUsername    string    `json:"author_username"`
	AuthorDisplayName string    `json:"author_display_name"`
	Title             string    `json:"title"`
	Body              string    `json:"body"`
	Pinned            bool      `json:"pinned"`
	Revision          int32     `json:"revision"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type GroupAnnouncementPage struct {
	Items      []GroupAnnouncement `json:"items" nullable:"false"`
	NextCursor string              `json:"next_cursor,omitempty"`
}

type expireInvitesArgs struct{}

func (expireInvitesArgs) Kind() string { return "expire_group_invites" }

type expireInvitesWorker struct {
	river.WorkerDefaults[expireInvitesArgs]
	pool *pgxpool.Pool
}

func (w *expireInvitesWorker) Work(ctx context.Context, _ *river.Job[expireInvitesArgs]) error {
	for {
		n, err := sqlc.New(w.pool).ExpireGroupInvites(ctx)
		if err != nil {
			return err
		}
		if n < 200 {
			return nil
		}
	}
}

func (*Extension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	return river.AddWorkerSafely(w, &expireInvitesWorker{pool: pool})
}

func (*Extension) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return expireInvitesArgs{}, nil },
			&river.PeriodicJobOpts{ID: "expire_group_invites"},
		),
	}
}

func (*Extension) Seed(ctx context.Context, pool *pgxpool.Pool) error {
	q := sqlc.New(pool)
	if err := q.SeedGroups(ctx); err != nil {
		return err
	}
	if err := q.SeedGroupMembers(ctx); err != nil {
		return err
	}
	return q.SeedGroupAnnouncements(ctx)
}

func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	rows, err := q.LockUserGroupsForClosure(ctx, uid)
	if err != nil {
		return err
	}
	if err := q.CancelUserGroupJoinRequests(ctx, uid); err != nil {
		return err
	}
	if err := q.RevokeUserGroupInvites(ctx, uid); err != nil {
		return err
	}
	for _, row := range rows {
		if row.Role == "" {
			continue
		}
		if row.Role == "owner" {
			owners, err := q.CountGroupOwners(ctx, row.ID)
			if err != nil {
				return err
			}
			if owners <= 1 {
				nextOwner, err := q.NextGroupOwnerCandidate(ctx, sqlc.NextGroupOwnerCandidateParams{
					GroupID:    row.ID,
					ExcludeUid: uid,
				})
				if err == nil && nextOwner != "" {
					if _, err := q.UpdateGroupMemberRole(ctx, sqlc.UpdateGroupMemberRoleParams{
						GroupID: row.ID,
						UserID:  nextOwner,
						Role:    "owner",
					}); err != nil {
						return err
					}
					if err := q.SetGroupOwner(ctx, sqlc.SetGroupOwnerParams{
						ID:      row.ID,
						OwnerID: nextOwner,
					}); err != nil {
						return err
					}
				} else if err != nil && err != pgx.ErrNoRows {
					return err
				} else {
					if _, err := q.TransitionGroupState(ctx, sqlc.TransitionGroupStateParams{
						ID:             row.ID,
						State:          "archived",
						DecisionReason: "",
					}); err != nil {
						return err
					}
				}
			}
		}
		affected, err := q.RemoveGroupMember(ctx, sqlc.RemoveGroupMemberParams{
			GroupID: row.ID,
			UserID:  uid,
			Status:  "left",
		})
		if err != nil {
			return err
		}
		if affected > 0 {
			if err := q.AdjustGroupMemberCount(ctx, sqlc.AdjustGroupMemberCountParams{
				ID:    row.ID,
				Delta: -1,
			}); err != nil {
				return err
			}
		}
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.CloseGroupTasksForUser(ctx, uid)
	})
}
