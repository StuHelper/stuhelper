package community

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
)

type Mutation struct {
	Key string `header:"Idempotency-Key" required:"true"`
}
type MutualAidInput struct {
	Status      string  `json:"status,omitempty" enum:"open,in_progress,completed,closed"`
	Location    *string `json:"location,omitempty" maxLength:"200"`
	TimeHint    *string `json:"time_hint,omitempty" maxLength:"200"`
	ContactHint *string `json:"contact_hint,omitempty" maxLength:"200"`
}

func (in MutualAidInput) merge(aid *MutualAid) error {
	if in.Status != "" && in.Status != aid.Status {
		return app.Invalid()
	}
	if in.Location != nil {
		aid.Location = *in.Location
	}
	if in.TimeHint != nil {
		aid.TimeHint = *in.TimeHint
	}
	if in.ContactHint != nil {
		aid.ContactHint = *in.ContactHint
	}
	return nil
}

type CommunityFields struct {
	Tags       []string        `json:"tags,omitempty" maxItems:"4" uniqueItems:"true"`
	Anonymous  *bool           `json:"anonymous,omitempty"`
	LinkedKind *string         `json:"linked_kind,omitempty" pattern:"^([a-z][a-z0-9_]{1,31})?$"`
	LinkedID   string          `json:"linked_id,omitempty" format:"uuid"`
	Aid        *MutualAidInput `json:"mutual_aid,omitempty"`
	Assets     []string        `json:"media_asset_ids,omitempty" maxItems:"9" uniqueItems:"true"`
}
type NewPost struct {
	CommunityFields
	Zone     string `json:"zone" enum:"square,mutual_aid"`
	Channel  string `json:"channel" pattern:"^[a-z][a-z0-9_]{1,31}$"`
	Title    string `json:"title" minLength:"1" maxLength:"120"`
	Body     string `json:"body" minLength:"1" maxLength:"8000"`
	CampusID string `json:"campus_id,omitempty" format:"uuid"`
}
type EditPost struct {
	app.ExpectedRevision
	CommunityFields
	Title string `json:"title,omitempty" minLength:"1" maxLength:"120"`
	Body  string `json:"body,omitempty" minLength:"1" maxLength:"8000"`
}
type CommunityReceipt struct {
	ID       string `json:"id"`
	Code     string `json:"short_code"`
	State    string `json:"state"`
	Revision int32  `json:"revision"`
	Task     string `json:"task_id,omitempty"`
}
type target struct {
	CommunityReceipt
	uid, sid, cid, school, campus, post, title, body, zone, channel, linkedKind, linkedID string
	anonymous, locked, live, schoolActive                                                 bool
	aid                                                                                   *MutualAid
}

func (t target) kind() string {
	if t.post != "" {
		return "community_comment"
	}
	return "community_post"
}
func (t target) scope() app.Scope { return scope(t.school, t.campus) }
func (t target) queue(ctx context.Context, tx pgx.Tx, suffix, actor, category, reason string) (CommunityReceipt, error) {
	var err error
	t.Task, err = moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "community", Sid: t.sid, Campus: t.cid, Target: t.ID, Kind: t.kind() + suffix, Revision: t.Revision, Reporter: actor, Category: category, Reason: reason, SearchText: t.Code + " " + t.title + " " + t.body})
	if errors.Is(err, moderation.ErrConflict) {
		return CommunityReceipt{}, app.Conflict()
	}
	return t.CommunityReceipt, err
}
func lock(ctx context.Context, tx pgx.Tx, id, code string, comment bool) (t target, err error) {
	// Always lock the thread first, including for comment decisions and withdrawals.
	q := sqlc.New(tx)
	var row sqlc.LockCommunityPostRow
	switch {
	case comment:
		var parent sqlc.LockCommunityPostForCommentRow
		parent, err = q.LockCommunityPostForComment(ctx, id)
		row = sqlc.LockCommunityPostRow(parent)
	case id != "":
		row, err = q.LockCommunityPost(ctx, id)
	default:
		var post sqlc.LockCommunityPostByCodeRow
		post, err = q.LockCommunityPostByCode(ctx, code)
		row = sqlc.LockCommunityPostRow(post)
	}
	if err != nil {
		return t, err
	}
	t.ID, t.Code, t.State, t.Revision = row.ID, row.ShortCode, row.State, row.Revision
	t.uid, t.sid, t.cid, t.school, t.campus = row.AuthorID, row.SchoolID, row.CampusID, row.Slug, row.Campus
	t.title, t.body, t.anonymous, t.locked, t.zone, t.channel = row.Title, row.Body, row.Anonymous, row.Locked, row.Zone, row.Channel
	t.linkedKind, t.linkedID = row.LinkedKind, row.LinkedID
	if row.MutualAid != nil {
		if err = json.Unmarshal(row.MutualAid, &t.aid); err != nil {
			return t, err
		}
	}
	// After a lock wait, the locking statement's snapshot can still show
	// the old post and linked target. Recheck both in a fresh snapshot.
	visibility, err := q.CommunityPostVisible(ctx, t.ID)
	t.live, t.schoolActive = visibility.Live, visibility.SchoolActive
	if err == nil && comment {
		t.post, t.ID, t.title = t.ID, id, ""
		commentRow, lockErr := q.LockCommunityComment(ctx, sqlc.LockCommunityCommentParams{ID: id, PostID: t.post})
		t.State, t.Revision, t.uid, t.body = commentRow.State, commentRow.Revision, commentRow.AuthorID, commentRow.Body
		t.anonymous = commentRow.Anonymous
		err = lockErr
	}
	return
}
func (t target) policy(ctx context.Context, tx pgx.Tx, anon bool) (string, error) {
	if t.locked && !app.CurrentSession(ctx).Allows(moderate, t.scope()) {
		return "", app.Forbidden()
	}
	rows, err := sqlc.New(tx).Settings(ctx, t.school)
	if err != nil {
		return "", err
	}
	values, err := app.ResolvePolicies(rows, t.school, []app.Definition{mode, anonymous, attachment.PostsEnabled})
	if err != nil {
		return "", err
	}
	enabled, _ := app.PolicyValue(values, attachment.PostsEnabled)
	allow, _ := app.PolicyValue(values, anonymous)
	if !enabled || anon && !allow {
		return "", app.Forbidden()
	}
	state, _ := app.PolicyValue(values, mode)
	return state, nil
}

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (t target) images(ctx context.Context, tx pgx.Tx, ids []string) error {
	q := sqlc.New(tx)
	if len(ids) > 9 {
		return app.Invalid()
	}
	// Lock shared staging assets in UUID order, independent of display order.
	sorted := slices.Clone(ids)
	for i, id := range sorted {
		if !uuid.MatchString(id) {
			return app.Invalid()
		}
		sorted[i] = strings.ToLower(id)
	}
	slices.Sort(sorted)
	if len(slices.Compact(sorted)) != len(ids) {
		return app.Invalid()
	}
	if len(ids) > 0 {
		existing, err := q.CommunityPostImages(ctx, t.ID)
		if err != nil {
			return err
		}
		same := len(existing) == len(ids)
		for i := 0; same && i < len(ids); i++ {
			same = strings.EqualFold(existing[i].ID, ids[i])
		}
		if same {
			return nil
		}
	}
	for _, id := range sorted {
		row, err := q.LockCommunityImage(ctx, sqlc.LockCommunityImageParams{ID: id, Uid: t.uid, PostID: t.ID})
		mime, size := row.MimeType, row.SizeBytes
		if err != nil {
			return err
		}
		if !attachment.RasterImage(mime) || size > attachment.CommunityImageMax {
			return app.Invalid()
		}
	}
	if err := q.DeleteCommunityImages(ctx, t.ID); err != nil {
		return err
	}
	for i, id := range ids {
		if err := q.BindCommunityImage(ctx, sqlc.BindCommunityImageParams{PostID: t.ID, SortOrder: int32(i), Asset: id}); err != nil {
			return err
		}
	}
	return attachment.Release(ctx, tx, t.uid, "community", t.ID)
}
func (t target) save(ctx context.Context, tx pgx.Tx, a *app.API, b CommunityFields, channel string) (CommunityReceipt, error) {
	q := sqlc.New(tx)
	create := t.ID == ""
	operation := "editCommunityPost"
	if create {
		t.channel = channel
		operation = "createCommunityPost"
	}
	t.title, t.body = strings.TrimSpace(t.title), strings.TrimSpace(t.body)
	if t.title == "" || t.body == "" {
		return CommunityReceipt{}, app.Invalid()
	}
	if a != nil {
		if prob := a.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "community.post",
			School:    t.school,
			Principal: app.Current(ctx),
			Operation: operation,
		}); prob != nil {
			return CommunityReceipt{}, prob
		}
	}
	for i, tag := range b.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || len([]rune(tag)) > 64 || slices.Contains(b.Tags[:i], tag) {
			return CommunityReceipt{}, app.Invalid()
		}
		b.Tags[i] = tag
	}
	if b.Anonymous != nil {
		t.anonymous = *b.Anonymous
	}
	state, err := t.policy(ctx, tx, t.anonymous)
	if err != nil {
		return CommunityReceipt{}, err
	}

	previousKind, previousID := t.linkedKind, t.linkedID
	newLink := b.LinkedKind != nil && (*b.LinkedKind != t.linkedKind || !strings.EqualFold(t.linkedID, b.LinkedID))
	if b.LinkedKind != nil {
		t.linkedKind, t.linkedID = *b.LinkedKind, b.LinkedID
	} else if b.LinkedID != "" {
		return CommunityReceipt{}, app.Invalid()
	}
	if (t.linkedKind == "") != (t.linkedID == "") {
		return CommunityReceipt{}, app.Invalid()
	}
	linkedExtAvail := true
	if t.linkedKind != "" {
		if t.linkedKind == "course" || t.linkedKind == "teacher" || t.linkedKind == "resource" {
			// A new reference must either precede the merge listener or see the redirected source.
			if newLink && (t.linkedKind == "course" || t.linkedKind == "teacher") {
				if t.linkedKind == "teacher" {
					_, err = q.LockCommunityTeacherLink(ctx, sqlc.LockCommunityTeacherLinkParams{SchoolID: t.sid, ID: t.linkedID})
				} else {
					_, err = q.LockCommunityCourseLink(ctx, sqlc.LockCommunityCourseLinkParams{SchoolID: t.sid, ID: t.linkedID})
				}
				if err != nil {
					return CommunityReceipt{}, err
				}
			}
			valid, err := q.CommunityLinkAvailable(ctx, sqlc.CommunityLinkAvailableParams{SchoolID: t.sid, Kind: t.linkedKind, ID: t.linkedID, ExtAvail: true})
			if err != nil {
				return CommunityReceipt{}, err
			}
			if !valid {
				return CommunityReceipt{}, app.NotFound()
			}
		} else {
			ext := a.CommunityExtensionForKind(t.linkedKind)
			if ext == nil {
				return CommunityReceipt{}, app.Invalid()
			}
			avail, verr := ext.ValidateLink(ctx, tx, t.sid, t.zone, t.channel, t.linkedKind, t.linkedID)
			if verr != nil {
				return CommunityReceipt{}, verr
			}
			if !avail {
				return CommunityReceipt{}, app.NotFound()
			}
			linkedExtAvail = true
		}
	}
	if t.zone == "mutual_aid" {
		if t.aid == nil {
			t.aid = &MutualAid{Status: "open"}
		}
		if b.Aid != nil {
			if err := b.Aid.merge(t.aid); err != nil {
				return CommunityReceipt{}, err
			}
		}
	} else if b.Aid != nil {
		return CommunityReceipt{}, app.Invalid()
	}
	var aid []byte
	if t.aid != nil {
		aid, err = json.Marshal(t.aid)
		if err != nil {
			return CommunityReceipt{}, err
		}
	}
	fields := append([]string{t.title, t.body}, b.Tags...)
	if t.aid != nil {
		fields = append(fields, t.aid.ContactHint, t.aid.Location, t.aid.TimeHint)
	}
	state, err = app.ScreenContent(ctx, tx, t.school, "community_post", state, fields...)
	if err != nil {
		return CommunityReceipt{}, err
	}
	if t.State == "pending" {
		state = "pending"
	}
	if create {
		if !a.ValidateCommunityChannel(t.zone, channel) {
			return CommunityReceipt{}, app.Invalid()
		}
		t.ID, err = number.Insert(ctx, tx, "community_posts_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
			t.Code = code
			return sqlc.New(sp).CreateCommunityPost(ctx, sqlc.CreateCommunityPostParams{
				Code:               code,
				SchoolID:           t.sid,
				Campus:             t.cid,
				Zone:               t.zone,
				Channel:            channel,
				Uid:                t.uid,
				Anonymous:          t.anonymous,
				State:              state,
				Title:              t.title,
				Body:               t.body,
				Tags:               b.Tags,
				LinkedKind:         t.linkedKind,
				LinkedID:           t.linkedID,
				LinkedExtAvailable: linkedExtAvail,
				MutualAid:          aid,
			})
		})
	} else {
		err = q.UpdateCommunityPost(ctx, sqlc.UpdateCommunityPostParams{
			Title:              t.title,
			Body:               t.body,
			Tags:               b.Tags,
			Anonymous:          t.anonymous,
			LinkedKind:         t.linkedKind,
			LinkedID:           t.linkedID,
			LinkedExtAvailable: linkedExtAvail,
			MutualAid:          aid,
			State:              state,
			ID:                 t.ID,
		})
	}
	if err != nil {
		return CommunityReceipt{}, err
	}
	if b.Assets != nil {
		if err = t.images(ctx, tx, b.Assets); err != nil {
			return CommunityReceipt{}, err
		}
	}
	oldState := t.State
	t.State = state
	t.Revision++
	if !create {
		if err = t.syncTasks(ctx, tx); err != nil {
			return CommunityReceipt{}, err
		}
		if state == "pending" {
			if err = q.FailCommunityPostTasks(ctx, t.ID); err != nil {
				return CommunityReceipt{}, err
			}
		}
	}
	if a != nil && (state == "published" && (create || oldState != "published" || newLink) ||
		oldState == "published" && state != "published") {
		event := t.lifecycle(state)
		event.PreviousLinkedKind, event.PreviousLinkedID = previousKind, previousID
		if err = a.NotifyContentLifecycle(ctx, tx, event); err != nil {
			return CommunityReceipt{}, err
		}
	}
	return t.submitted(ctx, tx)
}
func (t target) lifecycle(state string) app.ContentLifecycleEvent {
	event := app.ContentLifecycleEvent{Module: "community", Action: state, SchoolID: t.sid, TargetKind: t.kind(), TargetID: t.ID, AuthorID: t.uid}
	if t.post == "" {
		event.LinkedKind, event.LinkedID = t.linkedKind, t.linkedID
		event.PreviousLinkedKind, event.PreviousLinkedID = t.linkedKind, t.linkedID
	}
	return event
}

func publishComment(ctx context.Context, tx pgx.Tx, api *app.API, t target) error {
	if err := notifyComment(ctx, tx, api, t); err != nil || api == nil {
		return err
	}
	return api.NotifyContentLifecycle(ctx, tx, t.lifecycle("published"))
}

func (t target) submitted(ctx context.Context, tx pgx.Tx) (CommunityReceipt, error) {
	if t.State == "pending" {
		return t.queue(ctx, tx, "", t.uid, "", "")
	}
	return t.CommunityReceipt, nil
}
func (t target) syncTasks(ctx context.Context, tx pgx.Tx) error {
	return sqlc.New(tx).RefreshCommunityTasks(ctx, sqlc.RefreshCommunityTasksParams{Revision: t.Revision, SearchText: t.Code + " " + t.title + " " + t.body, TargetID: t.ID})
}

type NewComment struct {
	Parent    string `json:"parent_id,omitempty" format:"uuid"`
	Anonymous bool   `json:"anonymous,omitempty"`
	Body      string `json:"body" minLength:"1" maxLength:"4000"`
}

func notifyComment(ctx context.Context, tx pgx.Tx, api *app.API, t target) error {
	recipients, err := sqlc.New(tx).CommunityCommentRecipients(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, r := range recipients {
		if err = api.NotifyTx(ctx, tx, app.NotificationEvent{OwnerID: r.Uid, ActorID: t.uid, SourceModule: "community", TargetKind: r.TargetKind,
			TargetID: r.Target, TitleKey: "interaction.reply", DedupKey: "reply:" + t.ID + ":" + r.Uid}); err != nil {
			return err
		}
	}
	return nil
}

func (t target) comment(ctx context.Context, tx pgx.Tx, b NewComment, api *app.API) (CommunityReceipt, error) {
	if !t.live {
		return CommunityReceipt{}, app.NotFound()
	}
	if api != nil {
		if prob := api.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "community.comment",
			School:    t.school,
			Principal: app.Current(ctx),
			Operation: "createCommunityComment",
		}); prob != nil {
			return CommunityReceipt{}, prob
		}
	}
	state, err := t.policy(ctx, tx, b.Anonymous)
	if err != nil {
		return CommunityReceipt{}, err
	}
	t.body = strings.TrimSpace(b.Body)
	if t.body == "" {
		return CommunityReceipt{}, app.Invalid()
	}
	state, err = app.ScreenContent(ctx, tx, t.school, "community_comment", state, t.body)
	if err != nil {
		return CommunityReceipt{}, err
	}
	t.uid, t.post, t.title, t.State, t.Revision = app.Current(ctx).ID, t.ID, "", state, 1
	t.ID, err = sqlc.New(tx).CreateCommunityComment(ctx, sqlc.CreateCommunityCommentParams{
		PostID:    t.post,
		Parent:    b.Parent,
		SchoolID:  t.sid,
		Campus:    t.cid,
		Uid:       t.uid,
		Anonymous: b.Anonymous,
		State:     state,
		Body:      t.body,
	})
	if err != nil {
		return CommunityReceipt{}, err
	}
	if state == "published" {
		if err = sqlc.New(tx).AdjustCommentCount(ctx, sqlc.AdjustCommentCountParams{PostID: t.post, Delta: 1}); err != nil {
			return CommunityReceipt{}, err
		}
		if err = publishComment(ctx, tx, api, t); err != nil {
			return CommunityReceipt{}, err
		}
	}
	return t.submitted(ctx, tx)
}
func mutate(ctx context.Context, a *app.API, key, action string, in any, fn func(pgx.Tx, string) (CommunityReceipt, error)) (*out[CommunityReceipt], error) {
	return mutateScoped(ctx, a, "", key, action, "", "", in, fn)
}
func mutateScoped(ctx context.Context, a *app.API, opID, key, action, postCode, commentID string, in any, fn func(pgx.Tx, string) (CommunityReceipt, error)) (*out[CommunityReceipt], error) {
	return mutateAuthorized(ctx, a, key, action, in, func(tx pgx.Tx) error {
		if opID == "" {
			return nil
		}
		school, err := sqlc.New(tx).CommunityTargetSchool(ctx, sqlc.CommunityTargetSchoolParams{
			CommentID: commentID, Code: postCode,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if prob := a.CheckGuardScope(ctx, opID, school); prob != nil {
			return prob
		}
		return nil
	}, fn)
}

// Lock once and authorize against the current target before both writes and replays.
func interact(ctx context.Context, a *app.API, key, action, code, id string, in any, check func(target) *app.Problem, fn func(pgx.Tx, string, target) (CommunityReceipt, error)) (*out[CommunityReceipt], error) {
	var t target
	return mutateAuthorized(ctx, a, key, action, in, func(tx pgx.Tx) error {
		var err error
		t, err = lock(ctx, tx, id, code, id != "")
		if err != nil {
			return err
		}
		if prob := check(t); prob != nil {
			return prob
		}
		return nil
	}, func(tx pgx.Tx, uid string) (CommunityReceipt, error) {
		return fn(tx, uid, t)
	})
}

func mutateAuthorized(ctx context.Context, a *app.API, key, action string, in any, authorize func(pgx.Tx) error, fn func(pgx.Tx, string) (CommunityReceipt, error)) (*out[CommunityReceipt], error) {
	uid := app.Current(ctx).ID
	policy := app.UserActiveOnly
	if strings.HasPrefix(action, "withdraw:") {
		policy = app.UserAllowClosing
	}
	opts := app.ReplayOptions{
		Pool:    a.Pool(),
		Scope:   "community." + action + ":" + uid,
		Key:     key,
		Request: in,
		Authorize: func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, policy); err != nil {
				return err
			}
			return authorize(tx)
		},
	}
	return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (CommunityReceipt, error) {
		return fn(tx, uid)
	}))
}
func owner(ctx context.Context, tx pgx.Tx, id, code string, expected int32) (target, error) {
	t, err := lock(ctx, tx, id, code, id != "")
	if err != nil {
		return t, err
	}
	if t.uid != app.Current(ctx).ID {
		return t, app.Forbidden()
	}
	if t.Revision != expected || t.State == "withdrawn" {
		return t, app.Conflict()
	}
	return t, nil
}
