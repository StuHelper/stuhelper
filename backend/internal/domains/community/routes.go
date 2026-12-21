package community

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

type PostMutation struct {
	Mutation
	PostPath
}
type statusChange struct {
	PostMutation
	Body struct {
		app.ExpectedRevision
		Status string `json:"status" enum:"open,in_progress,completed,closed"`
	}
}
type CommunityRequest struct {
	Kind     string `json:"kind" enum:"report,appeal"`
	Category string `json:"category,omitempty" maxLength:"80"`
	Reason   string `json:"reason" minLength:"1" maxLength:"500"`
}

func request(ctx context.Context, a *app.API, key, id, code string, b CommunityRequest) (*out[CommunityReceipt], error) {
	return mutate(ctx, a, key, "request:"+id+code, b, func(tx pgx.Tx, uid string) (CommunityReceipt, error) {
		t, err := lock(ctx, tx, id, code, id != "")
		if err != nil {
			return CommunityReceipt{}, err
		}
		if b.Category != "" && moderation.CategoryCode(b.Category) == "" || strings.TrimSpace(b.Reason) == "" {
			return CommunityReceipt{}, app.Invalid()
		}
		if b.Kind == "report" && (!t.live || t.State != "published") {
			return CommunityReceipt{}, app.NotFound()
		}
		if b.Kind == "appeal" && (uid != t.uid || t.State != "hidden" && t.State != "removed") {
			return CommunityReceipt{}, app.Forbidden()
		}
		return t.queue(ctx, tx, "_"+b.Kind, uid, b.Category, b.Reason)
	})
}
func withdraw(ctx context.Context, a *app.API, key, id, code string, revision int32) (*out[CommunityReceipt], error) {
	return mutate(ctx, a, key, "withdraw:"+id+code, revision, func(tx pgx.Tx, _ string) (CommunityReceipt, error) {
		t, err := owner(ctx, tx, id, code, revision)
		if err != nil {
			return CommunityReceipt{}, err
		}
		if id == "" {
			if err = t.images(ctx, tx, nil); err != nil {
				return CommunityReceipt{}, err
			}
		}
		return t.transition(ctx, tx, "withdrawn", "")
	})
}
func (e *Extension) writes(a *app.API) {
	app.Register(a, op("POST", schoolPosts, "createCommunityPost"), write, func(ctx context.Context, i *struct {
		SchoolPath
		Mutation
		Body NewPost
	}) (*out[CommunityReceipt], error) {
		return mutate(ctx, a, i.Key, "create", i, func(tx pgx.Tx, uid string) (CommunityReceipt, error) {
			b := i.Body
			t := target{uid: uid, school: i.School, cid: b.CampusID, title: b.Title, body: b.Body, zone: b.Zone}
			err := tx.QueryRow(ctx, `SELECT s.id::text,coalesce(c.slug,'') FROM core.schools s LEFT JOIN core.campuses c ON c.school_id=s.id AND c.id=nullif($2,'')::uuid AND c.status='active'
 WHERE s.slug=$1 AND s.status='active' AND ($2='' OR c.id IS NOT NULL) FOR SHARE OF s`, t.school, t.cid).Scan(&t.sid, &t.campus)
			if err != nil {
				return CommunityReceipt{}, err
			}
			return t.save(ctx, tx, b.CommunityFields, b.Channel)
		})
	})
	app.Register(a, op("PATCH", postPath, "editCommunityPost"), write, func(ctx context.Context, i *struct {
		PostMutation
		Body EditPost
	}) (*out[CommunityReceipt], error) {
		// Empty arrays clear associations. Keep them distinct from omitted fields in replay hashes.
		return mutate(ctx, a, i.Key, "edit", []any{i, i.Body.Tags, i.Body.Assets}, func(tx pgx.Tx, _ string) (CommunityReceipt, error) {
			b := i.Body
			if b.LinkedKind != nil {
				// Serialize with catalog moves before locking the post and its new link.
				if _, err := tx.Exec(ctx, `SELECT s.id FROM core.schools s JOIN core.community_posts p ON p.school_id=s.id
 WHERE p.short_code=$1 FOR SHARE OF s`, i.Code); err != nil {
					return CommunityReceipt{}, err
				}
			}
			t, err := owner(ctx, tx, "", i.Code, b.Expected)
			if err != nil {
				return CommunityReceipt{}, err
			}
			if !t.schoolActive {
				return CommunityReceipt{}, app.NotFound()
			}
			if t.State != "published" && t.State != "pending" {
				return CommunityReceipt{}, app.Conflict()
			}
			if b.Title != "" {
				t.title = b.Title
			}
			if b.Body != "" {
				t.body = b.Body
			}
			return t.save(ctx, tx, b.CommunityFields, "")
		})
	})
	app.Register(a, op("PATCH", postPath+"/mutual-aid-status", "setMutualAidStatus"), write, func(ctx context.Context, i *statusChange) (*out[CommunityReceipt], error) {
		return mutate(ctx, a, i.Key, "status", i, func(tx pgx.Tx, _ string) (CommunityReceipt, error) {
			t, err := owner(ctx, tx, "", i.Code, i.Body.Expected)
			if err != nil {
				return CommunityReceipt{}, err
			}
			if !t.schoolActive {
				return CommunityReceipt{}, app.NotFound()
			}
			if t.zone != "mutual_aid" || t.State != "published" && t.State != "pending" {
				return CommunityReceipt{}, app.Conflict()
			}
			if _, err = t.policy(ctx, tx, false); err != nil {
				return CommunityReceipt{}, err
			}
			_, err = tx.Exec(ctx, `UPDATE core.community_posts SET mutual_aid=jsonb_set(coalesce(mutual_aid,'{}'),'{status}',to_jsonb($2::text)),revision=revision+1,updated_at=now() WHERE id=$1`, t.ID, i.Body.Status)
			if err != nil {
				return CommunityReceipt{}, err
			}
			t.Revision++
			return t.CommunityReceipt, t.syncTasks(ctx, tx)
		})
	})
	app.Register(a, op("DELETE", postPath, "withdrawCommunityPost"), write, func(ctx context.Context, i *struct {
		PostMutation
		Body app.ExpectedRevision
	}) (*out[CommunityReceipt], error) {
		return withdraw(ctx, a, i.Key, "", i.Code, i.Body.Expected)
	})
	app.Register(a, op("POST", postPath+"/comments", "createCommunityComment"), write, func(ctx context.Context, i *struct {
		PostMutation
		Body NewComment
	}) (*out[CommunityReceipt], error) {
		return mutate(ctx, a, i.Key, "comment", i, func(tx pgx.Tx, _ string) (CommunityReceipt, error) {
			t, err := lock(ctx, tx, "", i.Code, false)
			if err != nil {
				return CommunityReceipt{}, err
			}
			return t.comment(ctx, tx, i.Body, e.api)
		})
	})
	app.Register(a, op("DELETE", commentPath, "withdrawCommunityComment"), write, func(ctx context.Context, i *struct {
		app.ResourceID
		Mutation
		Body app.ExpectedRevision
	}) (*out[CommunityReceipt], error) {
		return withdraw(ctx, a, i.Key, i.ID, "", i.Body.Expected)
	})
	app.Register(a, op("POST", postPath+"/requests", "requestCommunityPost"), write, func(ctx context.Context, i *struct {
		PostMutation
		Body CommunityRequest
	}) (*out[CommunityReceipt], error) {
		return request(ctx, a, i.Key, "", i.Code, i.Body)
	})
	app.Register(a, op("POST", commentPath+"/requests", "requestCommunityComment"), write, func(ctx context.Context, i *struct {
		app.ResourceID
		Mutation
		Body CommunityRequest
	}) (*out[CommunityReceipt], error) {
		return request(ctx, a, i.Key, i.ID, "", i.Body)
	})
	for method, action := range map[string]string{"PUT": "likeCommunityPost", "DELETE": "unlikeCommunityPost"} {
		app.Register(a, op(method, postPath+"/like", action), write, func(ctx context.Context, i *PostMutation) (*out[CommunityReceipt], error) {
			return mutate(ctx, a, i.Key, action, i, func(tx pgx.Tx, uid string) (CommunityReceipt, error) {
				t, err := lock(ctx, tx, "", i.Code, false)
				if err != nil {
					return CommunityReceipt{}, err
				}
				if !t.live {
					return CommunityReceipt{}, app.NotFound()
				}
				query := `WITH changed AS (INSERT INTO core.community_post_likes(post_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING post_id)
 UPDATE core.community_posts SET like_count=like_count+1 FROM changed WHERE id=post_id`
				if method == "DELETE" {
					query = `WITH changed AS (DELETE FROM core.community_post_likes WHERE post_id=$1 AND user_id=$2 RETURNING post_id)
 UPDATE core.community_posts SET like_count=like_count-1 FROM changed WHERE id=post_id`
				}
				tag, err := tx.Exec(ctx, query, t.ID, uid)
				if err == nil && method == "PUT" && tag.RowsAffected() == 1 {
					hash := sha256.Sum256([]byte(uid))
					err = e.api.NotifyTx(ctx, tx, app.NotificationEvent{OwnerID: t.uid, ActorID: uid, SourceModule: e.Module(), TargetKind: t.kind(),
						TargetID: t.ID, TitleKey: "interaction.like", DedupKey: fmt.Sprintf("like:%x:%s:%s", hash[:8], t.kind(), t.ID)})
				}
				return t.CommunityReceipt, err
			})
		})
	}
}
