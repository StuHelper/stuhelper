package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func wikiExpectConstraint(t *testing.T, err error, code, name string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != code || pg.ConstraintName != name {
		t.Fatalf("want %s %s, got %v", code, name, err)
	}
}

func wikiExec(t *testing.T, p *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := p.Exec(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

type wikiImport struct{ school, page, revision string }

// Insert the published page before its first revision, without an intermediate
// creator, an UPDATE on history, or an explicit SET CONSTRAINTS.
func importWikiPage(t *testing.T, runtime *pgxpool.Pool) wikiImport {
	t.Helper()
	ctx := t.Context()
	var page wikiImport
	err := pgx.BeginFunc(ctx, runtime, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `WITH section AS (
 INSERT INTO core.wiki_sections(school_id,slug,names)
 SELECT id,'guides','{"zh-CN":"指南"}' FROM core.schools WHERE slug='east' RETURNING school_id,id
) INSERT INTO core.wiki_pages(school_id,section_id,short_code,state,active_revision_id)
 SELECT school_id,id,'1212343456','published',uuidv7() FROM section
 RETURNING school_id::text,id::text,active_revision_id::text`).Scan(&page.school, &page.page, &page.revision); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO core.wiki_revisions(id,page_id,version_no,origin,title,markdown,summary,content_hash)
 VALUES ($1,$2,1,'import','Guide','Welcome','First version',sha256('Welcome'))`, page.revision, page.page)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestWikiImportAndVisibility(t *testing.T) {
	t.Parallel()
	api, _ := testAPI(t, Config{DevSeed: true})
	ctx, p := t.Context(), api.Pool()
	v := importWikiPage(t, p)
	if err := New().VerifyCatalogGrants(ctx, p, api.Config().RuntimeRole); err != nil {
		t.Fatal(err)
	}
	if err := testpg.VerifyAuditImmutability(ctx, p); err != nil {
		t.Fatal(err)
	}
	_, err := p.Exec(ctx, `UPDATE core.wiki_pages SET active_revision_id=uuidv7() WHERE id=$1`, v.page)
	wikiExpectConstraint(t, err, "23503", "wiki_current_same_page")
	wikiExec(t, p, `INSERT INTO core.wiki_search(page_id,revision_id,short_code,title,body_text,parser_version)
 SELECT p.id,r.id,p.short_code,r.title,r.markdown,1 FROM core.wiki_pages p
 JOIN core.wiki_revisions r ON r.id=p.active_revision_id WHERE p.id=$1`, v.page)
	visible := func(wantPublic, wantEvidence bool) {
		t.Helper()
		var pages, revisions, search, targets, evidence bool
		err := p.QueryRow(ctx, `SELECT EXISTS(SELECT FROM core.visible_wiki_pages WHERE id=$1),
 EXISTS(SELECT FROM core.visible_wiki_revisions WHERE page_id=$1 AND markdown='Welcome'),
 EXISTS(SELECT FROM core.visible_wiki_search WHERE page_id=$1 AND title='Guide' AND body_text='Welcome'),
 EXISTS(SELECT FROM core.visible_targets WHERE target_kind='wiki' AND target_id=$1 AND title='Guide'),
 EXISTS(SELECT FROM core.visible_wiki_evidence WHERE page_id=$1)`, v.page).Scan(&pages, &revisions, &search, &targets, &evidence)
		if err != nil || pages != wantPublic || revisions != wantPublic || search != wantPublic || targets != wantPublic || evidence != wantEvidence {
			t.Fatalf("want public=%t evidence=%t, got page=%t revisions=%t search=%t targets=%t evidence=%t: %v", wantPublic, wantEvidence, pages, revisions, search, targets, evidence, err)
		}
	}
	visible(false, false)
	wikiExec(t, p, "INSERT INTO core.wiki_controls(page_id,revision_id) VALUES ($1,$2)", v.page, v.revision)
	visible(true, false)
	wikiExec(t, p, "UPDATE core.wiki_controls SET checked_at=now() WHERE page_id=$1", v.page)
	visible(true, true)
	wikiExec(t, p, "UPDATE core.wiki_pages SET ai_hold=true WHERE id=$1", v.page)
	visible(true, false)
	wikiExec(t, p, "UPDATE core.wiki_pages SET ai_hold=false,state='hidden' WHERE id=$1", v.page)
	visible(false, false)
	wikiExec(t, p, "UPDATE core.wiki_pages SET state='published' WHERE id=$1", v.page)
	wikiExec(t, p, "UPDATE core.wiki_controls SET suppressed=true,checked_at=NULL WHERE page_id=$1", v.page)
	visible(false, false)
}

func TestWikiMediaSchoolAndRetention(t *testing.T) {
	t.Parallel()
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	ctx, p := t.Context(), api.Pool()
	member := client{t: t, api: api}
	uid := member.login("member").ID
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.do("POST", "media/uploads?school=east", `{"purpose":"wiki_image","filename":"guide.png","declared_size":10}`, 422)
	v := importWikiPage(t, p)
	q := sqlc.New(p)
	west, err := q.UploadSchoolID(ctx, "west")
	if err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("c", 64)
	blob, err := q.CreateMediaBlob(ctx, sqlc.CreateMediaBlobParams{Driver: "local", Sha: digest, ProtectionClass: "standard", Size: 10, StoredSize: 10, Mime: "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := q.NewUploadID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	upload := sqlc.CreateMediaUploadParams{ID: id, Uid: uid, Purpose: "wiki_image", Filename: "guide.png", Size: 10, State: "open"}
	wikiExpectConstraint(t, q.CreateMediaUpload(ctx, upload), "23514", "wiki_upload_school")
	upload.School = v.school
	if err = q.CreateMediaUpload(ctx, upload); err != nil {
		t.Fatal(err)
	}
	claim, err := q.ClaimMediaUpload(ctx, sqlc.ClaimMediaUploadParams{ID: id, Uid: uid})
	if err != nil || claim.SchoolID != v.school || claim.School != "east" {
		t.Fatal(claim, err)
	}
	asset := sqlc.CreateMediaAssetParams{Uid: uid, Purpose: "wiki_image", Filename: upload.Filename, Mime: "image/png", Blob: blob.ID}
	_, err = q.CreateMediaAsset(ctx, asset)
	wikiExpectConstraint(t, err, "23514", "wiki_asset_school")
	asset.SchoolID = claim.SchoolID
	staging, err := q.CreateMediaAsset(ctx, asset)
	if err != nil {
		t.Fatal(err)
	}
	active, err := q.CreateSystemMediaAsset(ctx, sqlc.CreateSystemMediaAssetParams{SchoolID: v.school, Purpose: asset.Purpose, Filename: asset.Filename, Mime: asset.Mime, Blob: blob.ID, Module: "wiki", TargetID: v.page})
	if err != nil || active == staging {
		t.Fatal(active, err)
	}

	reuse := func(purpose, school string, want bool) {
		t.Helper()
		row, err := q.LockReusableBlob(ctx, sqlc.LockReusableBlobParams{Uid: uid, SchoolID: school, Purpose: purpose, Sha: digest, Size: 10, Driver: "local", ProtectionClass: "standard"})
		if want && (err != nil || row.ID != blob.ID) || !want && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("reuse %s school=%q got %v %v", purpose, school, row, err)
		}
	}
	reuse(asset.Purpose, v.school, true)
	reuse(asset.Purpose, west, false)
	reuse(asset.Purpose, "", false)
	wikiExec(t, p, "INSERT INTO core.wiki_images(page_id,asset_id) VALUES ($1,$2),($1,$3)", v.page, staging, active)
	wikiExec(t, p, "UPDATE core.media_assets SET created_at=now()-interval '2 days' WHERE id=$1", staging)
	release := func(want int) {
		t.Helper()
		if err := q.ReleaseMediaAssets(ctx, sqlc.ReleaseMediaAssetsParams{Module: "wiki", Targets: []string{v.page}}); err != nil {
			t.Fatal(err)
		}
		if _, err := q.ExpireStagingAssets(ctx); err != nil {
			t.Fatal(err)
		}
		var refs, live int
		if err := p.QueryRow(ctx, `SELECT ref_count,(SELECT count(*) FROM core.media_assets WHERE blob_id=$1 AND state<>'deleted')
 FROM core.media_blobs WHERE id=$1`, blob.ID).Scan(&refs, &live); err != nil || refs != want || live != want {
			t.Fatalf("want %d live assets, ref_count=%d live=%d: %v", want, refs, live, err)
		}
	}
	release(2)
	wikiExec(t, p, "DELETE FROM core.wiki_images WHERE page_id=$1", v.page)
	release(0)
	for _, purpose := range []string{"profile_avatar", "feedback_attachment", "teacher_homepage_image"} {
		asset.Purpose, asset.SchoolID = purpose, ""
		if _, err := q.CreateMediaAsset(ctx, asset); err != nil {
			t.Fatal(err)
		}
		reuse(purpose, "", true)
		reuse(purpose, west, true)
	}
}
