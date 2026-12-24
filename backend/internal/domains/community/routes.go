package community

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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

func request(ctx context.Context, a *app.API, opID, key, id, code string, b CommunityRequest) (*out[CommunityReceipt], error) {
	return mutate(ctx, a, key, "request:"+id+code, b, func(tx pgx.Tx, uid string) (CommunityReceipt, error) {
		t, err := lock(ctx, tx, id, code, id != "")
		if err != nil {
			return CommunityReceipt{}, err
		}
		if prob := a.CheckGuardScopeTx(ctx, tx, opID, t.school); prob != nil {
			return CommunityReceipt{}, prob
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
func withdraw(ctx context.Context, a *app.API, opID, key, id, code string, revision int32) (*out[CommunityReceipt], error) {
	return mutate(ctx, a, key, "withdraw:"+id+code, revision, func(tx pgx.Tx, _ string) (CommunityReceipt, error) {
		t, err := owner(ctx, tx, id, code, revision)
		if err != nil {
			return CommunityReceipt{}, err
		}
		if prob := a.CheckGuardScopeTx(ctx, tx, opID, t.school); prob != nil {
			return CommunityReceipt{}, prob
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
			row, err := sqlc.New(tx).LockCommunitySchool(ctx, sqlc.LockCommunitySchoolParams{Campus: t.cid, School: t.school})
			t.sid, t.campus = row.SID, row.Campus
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
				if err := sqlc.New(tx).LockCommunityPostSchool(ctx, i.Code); err != nil {
					return CommunityReceipt{}, err
				}
			}
			t, err := owner(ctx, tx, "", i.Code, b.Expected)
			if err != nil {
				return CommunityReceipt{}, err
			}
			if prob := a.CheckGuardScopeTx(ctx, tx, "editCommunityPost", t.school); prob != nil {
				return CommunityReceipt{}, prob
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
			if prob := a.CheckGuardScopeTx(ctx, tx, "setMutualAidStatus", t.school); prob != nil {
				return CommunityReceipt{}, prob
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
			err = sqlc.New(tx).SetMutualAidStatus(ctx, sqlc.SetMutualAidStatusParams{Status: i.Body.Status, ID: t.ID})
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
		return withdraw(ctx, a, "withdrawCommunityPost", i.Key, "", i.Code, i.Body.Expected)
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
			if prob := a.CheckGuardScopeTx(ctx, tx, "createCommunityComment", t.school); prob != nil {
				return CommunityReceipt{}, prob
			}
			return t.comment(ctx, tx, i.Body, e.api)
		})
	})
	app.Register(a, op("DELETE", commentPath, "withdrawCommunityComment"), write, func(ctx context.Context, i *struct {
		app.ResourceID
		Mutation
		Body app.ExpectedRevision
	}) (*out[CommunityReceipt], error) {
		return withdraw(ctx, a, "withdrawCommunityComment", i.Key, i.ID, "", i.Body.Expected)
	})
	app.Register(a, op("POST", postPath+"/requests", "requestCommunityPost"), write, func(ctx context.Context, i *struct {
		PostMutation
		Body CommunityRequest
	}) (*out[CommunityReceipt], error) {
		return request(ctx, a, "requestCommunityPost", i.Key, "", i.Code, i.Body)
	})
	app.Register(a, op("POST", commentPath+"/requests", "requestCommunityComment"), write, func(ctx context.Context, i *struct {
		app.ResourceID
		Mutation
		Body CommunityRequest
	}) (*out[CommunityReceipt], error) {
		return request(ctx, a, "requestCommunityComment", i.Key, i.ID, "", i.Body)
	})
	for method, action := range map[string]string{"PUT": "likeCommunityPost", "DELETE": "unlikeCommunityPost"} {
		app.Register(a, op(method, postPath+"/like", action), write, func(ctx context.Context, i *PostMutation) (*out[CommunityReceipt], error) {
			return mutate(ctx, a, i.Key, action, i, func(tx pgx.Tx, uid string) (CommunityReceipt, error) {
				t, err := lock(ctx, tx, "", i.Code, false)
				if err != nil {
					return CommunityReceipt{}, err
				}
				if prob := a.CheckGuardScopeTx(ctx, tx, action, t.school); prob != nil {
					return CommunityReceipt{}, prob
				}
				if !t.live {
					return CommunityReceipt{}, app.NotFound()
				}
				var affected int64
				if method == "DELETE" {
					affected, err = sqlc.New(tx).UnlikeCommunityPost(ctx, sqlc.UnlikeCommunityPostParams{PostID: t.ID, Uid: uid})
				} else {
					affected, err = sqlc.New(tx).LikeCommunityPost(ctx, sqlc.LikeCommunityPostParams{PostID: t.ID, Uid: uid})
				}
				if err == nil && method == "PUT" && affected == 1 {
					hash := sha256.Sum256([]byte(uid))
					err = e.api.NotifyTx(ctx, tx, app.NotificationEvent{OwnerID: t.uid, ActorID: uid, SourceModule: e.Module(), TargetKind: t.kind(),
						TargetID: t.ID, TitleKey: "interaction.like", DedupKey: fmt.Sprintf("like:%x:%s:%s", hash[:8], t.kind(), t.ID)})
				}
				return t.CommunityReceipt, err
			})
		})
	}
}
