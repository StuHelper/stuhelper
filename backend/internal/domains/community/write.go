package community

import (
	"context"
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
type CommunityFields struct {
	Tags       []string   `json:"tags,omitempty" maxItems:"4" uniqueItems:"true"`
	Anonymous  *bool      `json:"anonymous,omitempty"`
	LinkedKind *string    `json:"linked_kind,omitempty" pattern:"^(course|teacher|resource|)$"`
	LinkedID   string     `json:"linked_id,omitempty" format:"uuid"`
	Aid        *MutualAid `json:"mutual_aid,omitempty"`
	Assets     []string   `json:"media_asset_ids,omitempty" maxItems:"9" uniqueItems:"true"`
}
type NewPost struct {
	CommunityFields
	Zone     string `json:"zone" enum:"square,mutual_aid"`
	Channel  string `json:"channel" enum:"course,resource,campus,market,team,errand,agency"`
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
	uid, sid, cid, school, campus, post, title, body, zone, linkedKind, linkedID string
	anonymous, locked, live, schoolActive                                        bool
	aid                                                                          *MutualAid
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
	return t.CommunityReceipt, err
}
func lock(ctx context.Context, tx pgx.Tx, id, code string, comment bool) (t target, err error) {
	// Always lock the thread first, including for comment decisions and withdrawals.
	where := `p.short_code=$1`
	arg := code
	if id != "" {
		where = "p.id=$1"
		arg = id
	}
	if comment {
		where = "p.id=(SELECT post_id FROM core.community_comments WHERE id=$1)"
	}
	err = tx.QueryRow(ctx, `SELECT p.id::text,p.short_code,p.state,p.revision,p.author_id::text,p.school_id::text,coalesce(p.campus_id::text,''),s.slug,coalesce(c.slug,''),
 p.title,p.body,p.anonymous,p.locked,p.zone,p.mutual_aid,p.linked_kind,coalesce(p.linked_id::text,''),s.status='active'
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id WHERE `+where+" FOR UPDATE OF p", arg).Scan(&t.ID, &t.Code, &t.State, &t.Revision, &t.uid, &t.sid, &t.cid, &t.school, &t.campus, &t.title, &t.body, &t.anonymous, &t.locked, &t.zone, &t.aid, &t.linkedKind, &t.linkedID, &t.schoolActive)
	if err != nil {
		return t, err
	}
	// After a lock wait, the locking statement's snapshot can still show
	// the old post and linked target. Recheck both in a fresh snapshot.
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM core.visible_community_posts WHERE id=$1)", t.ID).Scan(&t.live)
	if err == nil && comment {
		t.post, t.ID, t.title = t.ID, id, ""
		err = tx.QueryRow(ctx, "SELECT state,revision,author_id::text,body,anonymous FROM core.community_comments WHERE id=$1 AND post_id=$2 FOR UPDATE", id, t.post).Scan(&t.State, &t.Revision, &t.uid, &t.body, &t.anonymous)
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
	for _, id := range sorted {
		var mime string
		var size int64
		err := tx.QueryRow(ctx, `SELECT mime_type,size_bytes FROM core.media_assets WHERE id=$1 AND owner_id=$2 AND purpose='community_image'
 AND (state='staging' OR (state='active' AND module='community' AND target_id=$3))
 FOR UPDATE`, id, t.uid, t.ID).Scan(&mime, &size)
		if err != nil {
			return err
		}
		if !attachment.RasterImage(mime) || size > attachment.CommunityImageMax {
			return app.Invalid()
		}
	}
	if _, err := tx.Exec(ctx, "DELETE FROM core.community_post_images WHERE post_id=$1", t.ID); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `WITH bound AS (UPDATE core.media_assets SET state='active',module='community',target_id=$1,updated_at=now() WHERE id=$2 RETURNING id)
 INSERT INTO core.community_post_images(post_id,media_asset_id,sort_order) SELECT $1,id,$3 FROM bound`, t.ID, id, i); err != nil {
			return err
		}
	}
	return attachment.Release(ctx, tx, t.uid, "community", t.ID)
}
func (t target) save(ctx context.Context, tx pgx.Tx, b CommunityFields, channel string) (CommunityReceipt, error) {
	create := t.ID == ""
	t.title, t.body = strings.TrimSpace(t.title), strings.TrimSpace(t.body)
	if t.title == "" || t.body == "" {
		return CommunityReceipt{}, app.Invalid()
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
	if t.State == "pending" {
		state = "pending"
	}
	newLink := b.LinkedKind != nil && (*b.LinkedKind != t.linkedKind || !strings.EqualFold(t.linkedID, b.LinkedID))
	if b.LinkedKind != nil {
		t.linkedKind, t.linkedID = *b.LinkedKind, b.LinkedID
	} else if b.LinkedID != "" {
		return CommunityReceipt{}, app.Invalid()
	}
	if (t.linkedKind == "") != (t.linkedID == "") {
		return CommunityReceipt{}, app.Invalid()
	}
	if t.linkedKind != "" {
		// A new reference must either precede the merge listener or see the redirected source.
		if newLink && (t.linkedKind == "course" || t.linkedKind == "teacher") {
			table := "core.courses"
			if t.linkedKind == "teacher" {
				table = "core.teachers"
			}
			var id string
			if err = tx.QueryRow(ctx, "SELECT id::text FROM "+table+" WHERE school_id=$1 AND id=$2 AND status='active' FOR SHARE", t.sid, t.linkedID).Scan(&id); err != nil {
				return CommunityReceipt{}, err
			}
		}
		var valid bool
		if err = tx.QueryRow(ctx, "SELECT core.community_link_available($1,$2,$3)", t.sid, t.linkedKind, t.linkedID).Scan(&valid); err != nil {
			return CommunityReceipt{}, err
		}
		if !valid {
			return CommunityReceipt{}, app.NotFound()
		}
	}
	if t.zone == "mutual_aid" {
		if t.aid == nil {
			t.aid = &MutualAid{Status: "open"}
		}
		if b.Aid != nil {
			if b.Aid.Status != "" && b.Aid.Status != t.aid.Status {
				return CommunityReceipt{}, app.Invalid()
			}
			b.Aid.Status = t.aid.Status
			t.aid = b.Aid
		}
	} else if b.Aid != nil {
		return CommunityReceipt{}, app.Invalid()
	}
	if create {
		if (t.zone == "mutual_aid") != (channel == "errand" || channel == "agency") {
			return CommunityReceipt{}, app.Invalid()
		}
		t.ID, err = number.Insert(ctx, tx, "community_posts_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
			var id string
			t.Code = code
			e := sp.QueryRow(ctx, `INSERT INTO core.community_posts(short_code,school_id,campus_id,zone,channel,author_id,anonymous,state,title,body,tags,linked_kind,linked_id,mutual_aid,published_at)
 VALUES($1,$2,nullif($3,'')::uuid,$4,$5,$6,$7,$8,$9,$10,coalesce($11::text[],'{}'),$12,nullif($13,'')::uuid,$14,CASE WHEN $8='published' THEN now() END) RETURNING id::text`,
				code, t.sid, t.cid, t.zone, channel, t.uid, t.anonymous, state, t.title, t.body, b.Tags, t.linkedKind, t.linkedID, t.aid).Scan(&id)
			return id, e
		})
	} else {
		_, err = tx.Exec(ctx, `UPDATE core.community_posts SET title=$2,body=$3,tags=coalesce($4::text[],tags),anonymous=$5,linked_kind=$6,linked_id=nullif($7,'')::uuid,mutual_aid=$8,state=$9,
 revision=revision+1,updated_at=now() WHERE id=$1`, t.ID, t.title, t.body, b.Tags, t.anonymous, t.linkedKind, t.linkedID, t.aid, state)
	}
	if err != nil {
		return CommunityReceipt{}, err
	}
	if b.Assets != nil {
		if err = t.images(ctx, tx, b.Assets); err != nil {
			return CommunityReceipt{}, err
		}
	}
	t.State = state
	t.Revision++
	if !create {
		if err = t.syncTasks(ctx, tx); err != nil {
			return CommunityReceipt{}, err
		}
		if state == "pending" {
			if _, err = tx.Exec(ctx, `UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now() WHERE target_id=$1 AND content_kind='community_post' AND state='waiting'`, t.ID); err != nil {
				return CommunityReceipt{}, err
			}
		}
	}
	return t.submitted(ctx, tx)
}
func (t target) submitted(ctx context.Context, tx pgx.Tx) (CommunityReceipt, error) {
	if t.State == "pending" {
		return t.queue(ctx, tx, "", t.uid, "", "")
	}
	return t.CommunityReceipt, nil
}
func (t target) syncTasks(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `UPDATE platform.moderation_tasks SET target_revision=$2,search_text=$3,updated_at=now(),revision=revision+1 WHERE module='community' AND target_id=$1 AND state='waiting'`, t.ID, t.Revision, t.Code+" "+t.title+" "+t.body)
	return err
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
	state, err := t.policy(ctx, tx, b.Anonymous)
	if err != nil {
		return CommunityReceipt{}, err
	}
	t.body = strings.TrimSpace(b.Body)
	if t.body == "" {
		return CommunityReceipt{}, app.Invalid()
	}
	t.uid, t.post, t.title, t.State, t.Revision = app.Current(ctx).ID, t.ID, "", state, 1
	err = tx.QueryRow(ctx, `INSERT INTO core.community_comments(post_id,parent_id,school_id,campus_id,author_id,anonymous,state,body,published_at)
 SELECT $1,nullif($2,'')::uuid,$3,nullif($4,'')::uuid,$5,$6,$7,$8,CASE WHEN $7='published' THEN now() END
 WHERE $2='' OR EXISTS(SELECT FROM core.community_comments WHERE id=nullif($2,'')::uuid AND post_id=$1 AND state='published') RETURNING id::text`,
		t.post, b.Parent, t.sid, t.cid, t.uid, b.Anonymous, state, t.body).Scan(&t.ID)
	if err != nil {
		return CommunityReceipt{}, err
	}
	if state == "published" {
		if _, err = tx.Exec(ctx, "UPDATE core.community_posts SET comment_count=comment_count+1 WHERE id=$1", t.post); err != nil {
			return CommunityReceipt{}, err
		}
		if err = notifyComment(ctx, tx, api, t); err != nil {
			return CommunityReceipt{}, err
		}
	}
	return t.submitted(ctx, tx)
}
func mutate(ctx context.Context, a *app.API, key, action string, in any, fn func(pgx.Tx, string) (CommunityReceipt, error)) (*out[CommunityReceipt], error) {
	uid := app.Current(ctx).ID
	policy := app.UserActiveOnly
	if strings.HasPrefix(action, "withdraw:") {
		policy = app.UserAllowClosing
	}
	opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "community." + action + ":" + uid, Key: key, Request: in}, policy)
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
