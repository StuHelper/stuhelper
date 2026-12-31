package community

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
)

func TestLinkedPostTasksAndAppealDecisions(t *testing.T) {
	ctx := t.Context()
	f := testdb.Open(t, app.New(nil), app.Config{}, nil)
	var post, school, uid, link string
	err := f.Owner.QueryRow(ctx, `
 WITH u AS (INSERT INTO identity.users(username,display_name) VALUES('link_author','Author') RETURNING id),
 s AS (INSERT INTO core.schools(slug,name) VALUES('test','Test') RETURNING id)
 INSERT INTO core.community_posts(short_code,school_id,author_id,zone,channel,state,title,body,linked_kind,linked_id)
 SELECT '1234567890',s.id,u.id,'mutual_aid','lab','published','Post','Body','lab_course',uuidv7() FROM u,s
 RETURNING id::text, school_id::text,author_id::text,linked_id::text`).Scan(&post, &school, &uid, &link)
	if err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error {
		input := sqlc.QueueTaskParams{Module: "community", Sid: school, Target: post, Revision: 1, Reporter: uid, SearchText: "keep"}
		task := moderation.Task{SchoolID: school, Module: "community", ContentKind: "community_post", TargetID: post}
		if _, err := moderation.RecordDirect(ctx, tx, task, moderation.Decision{Action: "hide"}, uid, 1, "hidden"); err != nil {
			return err
		}
		for _, kind := range []string{"community_post", "community_post_report", "community_post_appeal"} {
			input.Kind = kind
			id, ticket, err := moderation.EnqueueWithTicket(ctx, tx, input)
			if err != nil {
				return err
			}
			if id == "" || len(ticket) != 14 || !strings.HasPrefix(ticket, "RV"+time.Now().UTC().Format("060102")) {
				t.Fatal(ticket)
			}
		}
		for _, available := range []bool{false, false, true, true} {
			if err := app.SyncCommunityExtLinkAvailability(ctx, tx, "lab_course", link, available); err != nil {
				return err
			}
		}
		// A first-time flag cannot grant an appeal right without a penalty.
		input.Module, input.Kind = "reviews", "review_appeal"
		if _, err := moderation.Enqueue(ctx, tx, input); !errors.Is(err, moderation.ErrConflict) {
			t.Fatalf("initial flag: %v", err)
		}
		// A later decision about an append must not replace a real sanction.
		task.Module, task.ContentKind, task.TargetRevision = "reviews", "review", 1
		sanction, err := moderation.RecordDirect(ctx, tx, task, moderation.Decision{Action: "hide"}, uid, 2, "hidden")
		if err != nil {
			return err
		}
		task.ContentKind = "review_append"
		if _, err = moderation.RecordDirect(ctx, tx, task, moderation.Decision{Action: "reject"}, uid, 2, "hidden"); err != nil {
			return err
		}
		input.Revision = 2
		id, err := moderation.Enqueue(ctx, tx, input)
		if err != nil {
			return err
		}
		appeal, err := moderation.Get(ctx, tx, id)
		if err != nil {
			return err
		}
		if appeal.AppealDecisionID != sanction {
			t.Fatal(appeal.AppealDecisionID, sanction)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err = f.Owner.QueryRow(ctx, `SELECT count(*) FROM platform.moderation_tasks
 WHERE target_id=$1 AND module='community' AND state='waiting' AND revision=3 AND target_revision=3 AND search_text='keep'`, post).Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestCommunityPatchAndParentVisibility(t *testing.T) {
	current := MutualAid{Status: "open", Location: "A", TimeHint: "evening", ContactHint: "desk"}
	var input EditPost
	if err := json.Unmarshal([]byte(`{"mutual_aid":{"location":"B","time_hint":""}}`), &input); err != nil {
		t.Fatal(err)
	}
	if err := input.Aid.merge(&current); err != nil || current != (MutualAid{Status: "open", Location: "B", ContactHint: "desk"}) {
		t.Fatal(current, err)
	}
	if err := (MutualAidInput{Status: "closed"}).merge(&current); err == nil {
		t.Fatal("status changed outside its own route")
	}
	comment := target{post: "parent", live: false}
	if _, err := comment.transition(t.Context(), nil, "published", ""); err == nil {
		t.Fatal("published under unavailable thread")
	}
	if event := comment.lifecycle("published"); event.TargetKind != "community_comment" || event.LinkedID != "" {
		t.Fatal(event)
	}
}
