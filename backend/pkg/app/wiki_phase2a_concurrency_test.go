package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
	"github.com/jackc/pgx/v5"
)

// Signal the second writer only after PostgreSQL reports that the first is
// actually waiting on the barrier. Neither sleeps nor client start order prove it.
func (f wikiFixture) pageBarrier(fn func(pgx.Tx)) {
	t := f.root.t
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.wiki_pages WHERE id=$1 FOR UPDATE", f.rootPage.ID); err != nil {
			return err
		}
		fn(tx)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWiki2RevocationAtPageLock(t *testing.T) {
	for _, permission := range []string{"wiki.edit.trusted", "wiki.moderate", "moderation.decide"} {
		t.Run(permission, func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			binding := f.grantWiki(permission)
			path := f.path() + "/submissions"
			body := f.change("new", 1, f.rootPage.Revision.ID)
			switch permission {
			case "wiki.edit.trusted":
				f.mode("trusted_publish", 0)
			case "wiki.moderate":
				path = f.admin() + "/checks"
				body = fmt.Sprintf(`{"revision_id":%q,"expected_page_revision":1,"reason":"patrol"}`, f.rootPage.Revision.ID)
			case "moderation.decide":
				sub := f.submit(f.root, body)
				path = decisionPath(sub.TaskID)
				body = wikiApprove
			}
			var status <-chan int
			f.pageBarrier(func(tx pgx.Tx) {
				status = requestStatus(f.member, "POST", path, body)
				f.waitBlocked(tx, 1)
				if _, err := tx.Exec(t.Context(), "DELETE FROM platform.role_bindings WHERE id=$1", binding); err != nil {
					t.Fatal(err)
				}
			})
			if got := <-status; got != 403 {
				t.Fatalf("revoked during page lock: %d", got)
			}
			f.count(1, "SELECT count(*) FROM core.wiki_pages WHERE id=$1 AND revision=1", f.rootPage.ID)
			if permission == "wiki.edit.trusted" {
				f.count(0, "SELECT count(*) FROM core.wiki_submissions")
			}
		})
	}
}

func TestWiki2ClosureApprovalOrder(t *testing.T) {
	for _, approvalFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("approvalFirst_%t", approvalFirst), func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			sub := f.submit(f.member, f.change("retained if approved", 1, f.rootPage.Revision.ID))
			f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()-interval '1 minute' WHERE username='member'")
			var status <-chan int
			closed := make(chan error, 1)
			closeUser := func() {
				go func() {
					n, err := f.root.api.FinalizeExpiredClosures(ctx)
					if err == nil && n != 1 {
						err = fmt.Errorf("finalized %d accounts", n)
					}
					closed <- err
				}()
			}
			approve := func() { status = requestStatus(f.root, "POST", decisionPath(sub.TaskID), wikiApprove) }
			f.pageBarrier(func(tx pgx.Tx) {
				if approvalFirst {
					approve()
				} else {
					closeUser()
				}
				f.waitBlocked(tx, 1)
				if approvalFirst {
					closeUser()
				} else {
					approve()
				}
				f.waitBlocked(tx, 2)
			})
			if err := <-closed; err != nil {
				t.Fatal(err)
			}
			want, versions, action := 409, 1, "account_closed"
			if approvalFirst {
				want, versions, action = 200, 2, "approve"
			}
			if got := <-status; got != want {
				t.Fatalf("got %d want %d", got, want)
			}
			f.count(versions, "SELECT count(*) FROM core.wiki_revisions WHERE page_id=$1", f.rootPage.ID)
			f.count(0, "SELECT count(*) FROM core.wiki_credits")
			f.count(0, "SELECT count(*) FROM core.wiki_submissions")
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND decision_action=$2 AND search_text='' AND payload='{}'", sub.TaskID, action)
		})
	}
}

type wikiHTTPResult struct {
	status int
	code   string
}

func wikiWriter(c client, path, body string) <-chan wikiHTTPResult {
	ch := make(chan wikiHTTPResult, 1)
	go func() {
		req := httptest.NewRequest("POST", "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Origin", localOrigin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", rand.Text())
		for _, cookie := range c.cookies {
			req.AddCookie(cookie)
			if cookie.Name == "stuhelper_csrf" {
				req.Header.Set("X-CSRF-Token", cookie.Value)
			}
		}
		res := httptest.NewRecorder()
		c.api.ServeHTTP(res, req)
		var problem Problem
		if res.Code != 200 {
			_ = json.Unmarshal(res.Body.Bytes(), &problem)
		}
		ch <- wikiHTTPResult{res.Code, problem.Code}
	}()
	return ch
}

func TestWikiRollbackAndSuppressRoot(t *testing.T) {
	for _, rollbackFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("rollbackFirst_%t", rollbackFirst), func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			p := f.rootPage
			rollback := func(revision int) <-chan wikiHTTPResult {
				return wikiWriter(f.root, f.admin()+"/rollbacks", fmt.Sprintf(`{"target_revision_id":%q,"expected_page_revision":%d,"summary":"recover"}`, p.Revision.ID, revision))
			}
			suppress := func(revision int) <-chan wikiHTTPResult {
				return wikiWriter(f.root, f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":%d}`, p.Revision.ID, revision))
			}
			a, b := rollback, suppress
			if !rollbackFirst {
				a, b = b, a
			}
			var first, second <-chan wikiHTTPResult
			f.pageBarrier(func(tx pgx.Tx) {
				first = a(1)
				f.waitBlocked(tx, 1)
				second = b(1)
				f.waitBlocked(tx, 2)
			})
			if a, b := <-first, <-second; a.status != 200 || b.status != 409 || b.code != "wiki_page_changed" {
				t.Fatal(a, b)
			}
			if rollbackFirst {
				f.count(1, "SELECT count(*) FROM core.wiki_controls WHERE checked_from_revision_id=$1 AND checked_at IS NOT NULL", p.Revision.ID)
				if result := <-suppress(2); result.status != 200 {
					t.Fatal(result)
				}
			} else {
				if result := <-rollback(2); result.status != 409 || result.code != "conflict" {
					t.Fatal(result)
				}
				f.count(1, "SELECT count(*) FROM core.wiki_revisions WHERE page_id=$1", p.ID)
			}
			f.count(1, "SELECT count(*) FROM core.wiki_controls WHERE revision_id=$1 AND suppressed", p.Revision.ID)
			f.count(0, "SELECT count(*) FROM core.wiki_controls WHERE page_id=$1 AND checked_from_revision_id IS NOT NULL", p.ID)
			f.count(0, "SELECT count(*) FROM core.visible_wiki_evidence WHERE page_id=$1", p.ID)
		})
	}
}

func TestWiki2ConcurrentBase(t *testing.T) {
	for _, kind := range []string{"direct", "review"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			f.mode("trusted_publish", 0)
			f.grantWiki("wiki.edit.trusted")
			type request struct {
				c          client
				path, body string
			}
			var requests []request
			for i, c := range []client{f.member, f.root} {
				body := f.change(fmt.Sprintf("change %d", i), 1, f.rootPage.Revision.ID)
				if kind == "review" {
					sub := f.submit(c, strings.TrimSuffix(body, "}")+`,"request_review":true}`)
					actor := f.root
					if i == 1 {
						actor = f.member
						f.grantWiki("moderation.decide")
					}
					requests = append(requests, request{actor, decisionPath(sub.TaskID), wikiApprove})
				} else {
					requests = append(requests, request{c, f.path() + "/submissions", body})
				}
			}
			var results []<-chan wikiHTTPResult
			f.pageBarrier(func(tx pgx.Tx) {
				for i, r := range requests {
					results = append(results, wikiWriter(r.c, r.path, r.body))
					f.waitBlocked(tx, i+1)
				}
			})
			a, b := <-results[0], <-results[1]
			if a.status == 409 {
				a, b = b, a
			}
			if a.status != 200 || b.status != 409 || b.code != "wiki_base_changed" {
				t.Fatal(a, b)
			}
			f.count(1, `SELECT count(*) FROM core.wiki_revisions WHERE page_id=$1 AND version_no=2`, f.rootPage.ID)
			f.count(0, `SELECT count(*) FROM platform.moderation_tasks WHERE module='wiki' AND state='waiting'`)
			if kind == "review" {
				f.count(1, `SELECT count(*) FROM platform.moderation_tasks WHERE decision_action='superseded'`)
			}
		})
	}
}

func TestWiki2PageChange(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	body := f.change("pending", 1, f.rootPage.Revision.ID)
	f.root.do("PUT", f.admin()+"/protection", `{"expected_page_revision":1,"protection":"open"}`, 200)
	if p := decode[Problem](t, f.member.do("POST", f.path()+"/submissions", body, 409)); p.Code != "wiki_page_changed" {
		t.Fatal(p)
	}
	sub := f.submit(f.member, f.change("waiting", 2, f.rootPage.Revision.ID))
	f.root.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
	if p := decode[Problem](t, f.root.do("POST", decisionPath(sub.TaskID), wikiDecision, 409)); p.Code != "wiki_task_stale" {
		t.Fatal(p)
	}
	if got := decode[wiki.WikiSubmission](t, f.member.do("GET", wikiBase+"me/submissions/"+sub.SubmissionID, "", 200)); got.Action != "reject" || got.Markdown != "waiting" {
		t.Fatal(got)
	}
}

func TestWiki2CrossLinkLockConflict(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	f.mode("trusted_publish", 0)
	f.grantWiki("wiki.edit.trusted")
	body := f.change("[related](wiki://"+f.child.ShortCode+")", 1, f.rootPage.Revision.ID)
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.wiki_pages WHERE id=$1 FOR UPDATE", f.child.ID); err != nil {
			return err
		}
		select {
		case status := <-requestStatus(f.member, "POST", f.path()+"/submissions", body):
			if status != 409 {
				t.Fatalf("link constraint lock: %d", status)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("waited on reciprocal FK lock")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM core.wiki_revisions WHERE page_id=$1", f.rootPage.ID)
	f.count(1, "SELECT count(*) FROM core.wiki_search WHERE revision_id=$1", f.rootPage.Revision.ID)
	f.count(2, "SELECT count(*) FROM core.wiki_links WHERE revision_id=$1", f.rootPage.Revision.ID)
	if got := f.submit(f.member, body); got.State != "published" {
		t.Fatal(got)
	}
}

// Block the real HTTP writer on a row it needs after LockWikiPage. The other
// page must be able to publish a backlink before we release that barrier.
func TestWiki2PublishWhileLinkedPageBusy(t *testing.T) {
	for _, operation := range []string{"save_draft", "submit", "patrol"} {
		t.Run(operation, func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			p, child := f.rootPage, f.child
			f.mode("trusted_publish", 0)
			method := "POST"
			var lock, id, path, body string
			switch operation {
			case "save_draft":
				id = f.draft().ID
				lock = "SELECT id FROM core.wiki_drafts WHERE id=$1 FOR UPDATE"
				method, path = "PUT", wikiBase+"me/drafts/"+id
				body = `{"expected_draft_revision":1,"markdown":"updated draft"}`
			case "submit":
				f.grantWiki("wiki.edit.trusted")
				id = wikiUpload(f.member, f.in.Images["assets/map.png"].Data, false, 200).Asset
				lock = "SELECT id FROM core.media_assets WHERE id=$1 FOR UPDATE"
				path = f.path() + "/submissions"
				body = f.change("[child](wiki://"+child.ShortCode+") ![map](wiki-asset://"+id+")", 1, p.Revision.ID)
			case "patrol":
				f.grantWiki("wiki.moderate")
				id = p.Revision.ID
				lock = "SELECT revision_id FROM core.wiki_controls WHERE revision_id=$1 FOR UPDATE"
				path = f.admin() + "/checks"
				body = fmt.Sprintf(`{"revision_id":%q,"expected_page_revision":1,"reason":"patrol"}`, id)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			var writer <-chan int
			err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, lock, id); err != nil {
					return err
				}
				writer = requestStatus(f.member, method, path, body)
				f.waitBlocked(tx, 1)
				backlink := f.change("[root](wiki://"+p.ShortCode+")", 1, child.Revision.ID)
				select {
				case got := <-wikiWriter(f.root, wikiBase+"pages/"+child.ShortCode+"/submissions", backlink):
					if got.status != 200 {
						return fmt.Errorf("backlink publication: %+v", got)
					}
				case <-ctx.Done():
					return ctx.Err()
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-writer:
				if got != 200 {
					t.Fatalf("page writer: %d", got)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			f.count(1, `SELECT count(*) FROM core.wiki_links l JOIN core.wiki_revisions r ON r.id=l.revision_id
				WHERE l.page_id=$1 AND l.target_id=$2 AND r.version_no=2`, child.ID, p.ID)
			f.count(1, "SELECT count(*) FROM core.wiki_links WHERE page_id=$1 AND target_id=$2", p.ID, child.ID)
		})
	}
}
