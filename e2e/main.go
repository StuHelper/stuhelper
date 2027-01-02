// Command e2e provisions a disposable PG18 database per browser spec.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/StuHelper/stuhelper/backend/pkg/testoidc"
	"github.com/jackc/pgx/v5"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	spec := flag.String("spec", "", "run a single spec (e.g. catalog-search.spec.mjs)")
	grep := flag.String("grep", "", "filter test titles within -spec")
	flag.Parse()
	files, err := filepath.Glob("e2e/*.spec.mjs")
	if err != nil {
		return err
	}
	if flag.NArg() != 0 || (*grep != "" && *spec == "") {
		return errors.New("usage: go run ./e2e [-spec file.spec.mjs [-grep pattern]]")
	}
	if *spec != "" {
		if !slices.Contains(files, "e2e/"+*spec) {
			return fmt.Errorf("unknown spec %q", *spec)
		}
		return runSpecs([]string{*spec}, *grep)
	}
	if err := verifySpecs(files); err != nil {
		return err
	}
	// Start the long layout matrix first so it can overlap the shorter specs.
	if i := slices.Index(files, "e2e/visual-layout-parity.spec.mjs"); i > 0 {
		files[0], files[i] = files[i], files[0]
	}
	return runSpecs(files, "")
}

func verifySpecs(files []string) error {
	required := []string{
		"community-favorites.spec.mjs", "groups.spec.mjs", "notifications.spec.mjs", "openplatform.spec.mjs", "resources.spec.mjs", "reviews-moderation.spec.mjs",
		"auth-profile.spec.mjs",
		"catalog-search.spec.mjs",
		"sso.spec.mjs",
		"mobile-triage.spec.mjs",
		"multi-client-session.spec.mjs",
		"legal-review-faq.spec.mjs",
		"profile-screening-admin.spec.mjs",
		"reviews-search-compare-feedback.spec.mjs",
		"schedule-teacher-homepage.spec.mjs",
		"storage-encryption.spec.mjs",
		"wiki.spec.mjs",
		"wiki-collab.spec.mjs",
		"wiki-delegate.spec.mjs",
		"visual-layout-parity.spec.mjs",
	}
	for _, required := range required {
		if !slices.Contains(files, "e2e/"+required) {
			return fmt.Errorf("missing %s", required)
		}
	}
	if len(files) != len(required) {
		return fmt.Errorf("unexpected browser specs %v; register new fixtures and postconditions", files)
	}
	return nil
}

func runSpecs(files []string, grep string) error {
	jobs := 3
	if raw := os.Getenv("E2E_JOBS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return errors.New("E2E_JOBS must be a positive integer")
		}
		jobs = n
	}
	ctx := context.Background()
	template, stop, err := testpg.Start(ctx)
	if err != nil {
		return err
	}
	defer stop()
	root, err := os.MkdirTemp("", "stuhelper-e2e-template-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	migrate := exec.Command("bin/server", "migrate")
	migrate.Env = append(os.Environ(), "DATABASE_URL="+template.Owner, "STUHELPER_DEV_SEED=1",
		"STUHELPER_STORAGE_ROOT="+root, "STUHELPER_ORIGINS=http://127.0.0.1")
	migrate.Stderr = os.Stderr
	if err := migrate.Run(); err != nil {
		return err
	}

	if err := template.SealTemplate(ctx); err != nil {
		return err
	}
	// Finish the extra build before reserving ports for any preview server.
	for _, file := range files {
		if filepath.Base(file) == "visual-layout-parity.spec.mjs" {
			build := exec.Command("node", "node_modules/vite/bin/vite.js", "build", "apps/admin", "--outDir", "dist/subpath")
			build.Env = append(os.Environ(), "VITE_BASE=/admin/")
			build.Stdout, build.Stderr = os.Stdout, os.Stderr
			if err := build.Run(); err != nil {
				return err
			}
			break
		}
	}

	work := make(chan int, len(files))
	for i := range files {
		work <- i
	}
	close(work)
	errs := make([]error, len(files))
	var wg sync.WaitGroup
	var assigned sync.Map
	for range min(jobs, len(files)) {
		wg.Go(func() {
			for i := range work {
				spec := filepath.Base(files[i])
				if err := runSpec(template, root, spec, grep, &assigned); err != nil {
					errs[i] = fmt.Errorf("%s: %w", spec, err)
				}
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// Keep addresses unique across workers after the listeners are closed but
// before Playwright starts the API and preview servers.
func freeAddresses(assigned *sync.Map) ([3]string, error) {
	var addresses [3]string
	for i := 0; i < len(addresses); {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return addresses, err
		}
		addr := listener.Addr().String()
		_ = listener.Close()
		if _, used := assigned.LoadOrStore(addr, true); !used {
			addresses[i] = addr
			i++
		}
	}
	return addresses, nil
}

// Every spec owns its database, OIDC issuer, storage and server processes.
// No consent, policies or pagination fixtures can leak between domains.
func runSpec(template testpg.Database, source, spec, grep string, assigned *sync.Map) error {
	root, err := os.MkdirTemp("", "stuhelper-e2e-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	if err := os.CopyFS(root, os.DirFS(source)); err != nil {
		return err
	}
	env := append(os.Environ(), "STUHELPER_STORAGE_ROOT="+root)
	ctx := context.Background()
	d, stop, err := template.Clone(ctx)
	if err != nil {
		return err
	}
	defer stop()
	grants := exec.Command("bin/server", "print-grants")
	grants.Env = append(env, "DATABASE_URL="+d.Owner, "STUHELPER_RUNTIME_ROLE="+d.Role)
	grants.Stderr = os.Stderr
	sql, err := grants.Output()
	if err != nil {
		return err
	}
	p, err := app.Open(ctx, d.Owner)
	if err != nil {
		return err
	}
	defer p.Close()
	if _, err = p.Exec(ctx, string(sql)); err != nil {
		return err
	}
	var memberID string
	if err = p.QueryRow(ctx, "SELECT id::text FROM identity.users WHERE username='member'").Scan(&memberID); err != nil {
		return err
	}
	wikiOperators := spec == "wiki-collab.spec.mjs" || spec == "wiki-delegate.spec.mjs"
	if spec == "wiki.spec.mjs" || wikiOperators {
		var actor string
		if err = p.QueryRow(ctx, "SELECT id::text FROM identity.users WHERE username='admin'").Scan(&actor); err != nil {
			return err
		}
		if err = seedWiki(ctx, d.Runtime, root, actor); err != nil {
			return err
		}
	}
	if wikiOperators {
		if _, err = p.Exec(ctx, `INSERT INTO identity.users(username,display_name,password_hash)
         SELECT name,name,u.password_hash FROM identity.users u,
           unnest(ARRAY['wiki_reviewer','wiki_manager']) AS name WHERE u.username='member'`); err != nil {
			return err
		}
	}
	if spec == "community-favorites.spec.mjs" || spec == "mobile-triage.spec.mjs" {
		// The scoped reviewer must be independent of the author and the super admin.
		if _, err = p.Exec(ctx, `INSERT INTO identity.users(username,display_name,password_hash)
 SELECT 'queue_reviewer','Queue reviewer',password_hash FROM identity.users WHERE username='member'`); err != nil {
			return err
		}
	}
	if spec == "reviews-search-compare-feedback.spec.mjs" {
		// Keep both courses above the rating threshold, with distinct series.
		_, err = p.Exec(ctx, `WITH reviewers AS (
 INSERT INTO identity.users(username,display_name)
 SELECT 'compare_'||i,'Compare '||i FROM generate_series(1,3) i RETURNING id
), targets AS (
 SELECT c.id,c.school_id,c.campus_id,c.course_code,
 (SELECT tc.term_id FROM core.term_courses tc JOIN core.terms tm ON tm.id=tc.term_id
  WHERE tc.course_id=c.id AND tm.starts_on<=current_date ORDER BY tm.starts_on DESC LIMIT 1) AS term
 FROM core.courses c JOIN core.schools s ON s.id=c.school_id
 WHERE s.slug='east' AND c.course_code IN ('MATH101','MATH102')
)
 INSERT INTO core.reviews(short_code,school_id,campus_id,kind,target_kind,target_id,term_id,author_id,enrollment_status,state,body,ratings,published_at)
 SELECT (8500000000+row_number() OVER(ORDER BY c.id,u.id))::text,c.school_id,c.campus_id,'course','course',c.id,c.term,u.id,'unknown','published','Comparison sample',
 CASE WHEN c.course_code='MATH101' THEN '{"recommendation":5,"quality":4,"difficulty":3,"workload":2,"grading":1}'::jsonb
 ELSE '{"recommendation":2,"quality":3,"difficulty":4,"workload":5,"grading":1}'::jsonb END,now()
 FROM targets c CROSS JOIN reviewers u`)
		if err != nil {
			return err
		}
	}
	if spec == "resources.spec.mjs" || spec == "community-favorites.spec.mjs" {
		// One full cursor page plus a trailing row for public, owner and admin views.
		if _, err = p.Exec(ctx, `
 INSERT INTO core.resources(short_code,school_id,campus_id,course_id,uploader_id,category_id,title,origin_kind,state,published_at)
 SELECT (8100000000+i)::text,c.school_id,c.campus_id,c.id,u.id,k.id,'Pagination fixture '||i,'original','published',now()
 FROM generate_series(1,31) i,core.courses c,identity.users u,core.resource_categories k
 WHERE c.course_code='MATH101' AND u.username='member' AND k.school_id=c.school_id AND k.slug='slides';
 WITH v AS (INSERT INTO core.resource_versions(resource_id,version_no,state,category_id,title,origin_kind)
 SELECT id,1,state,category_id,title,origin_kind FROM core.resources WHERE title LIKE 'Pagination fixture %' RETURNING id,resource_id)
 UPDATE core.resources r SET active_version_id=v.id FROM v WHERE r.id=v.resource_id`); err != nil {
			return err
		}
	}
	if spec == "schedule-teacher-homepage.spec.mjs" {
		// All demo terms already have offerings. Create an empty current term for the UI flow.
		if _, err = p.Exec(ctx, `INSERT INTO core.terms(school_id,code,name,starts_on,ends_on,order_key)
 SELECT id,'e2e-current','Current semester',current_date-7,current_date+90,20263 FROM core.schools WHERE slug='east'`); err != nil {
			return err
		}
		// Seed a scraped ambiguous teacher homepage profile on an allowlisted domain so the browser E2E can exercise match binding, field hiding, override portrait, reveal contacts, and complaint moderation end-to-end.
		if _, err = p.Exec(ctx, `
 WITH s AS (SELECT id FROM core.schools WHERE slug='east'),
      t AS (SELECT id, name FROM core.teachers WHERE school_id=(SELECT id FROM s) AND status='active' ORDER BY name, id LIMIT 1),
      al AS (
        INSERT INTO core.teacher_homepage_allowlists(school_id, allowed_domains, allowed_fields, fields_customized, excluded_photo_sha256s, revision)
        SELECT id, ARRAY['faculty.example.edu'], '[]'::jsonb, false, ARRAY[]::text[], 1 FROM s
      ),
      site AS (
        INSERT INTO core.teacher_homepage_sites(school_id, code, name, base_url, adapter_key, enabled)
        SELECT id, 'main-faculty', 'Main Faculty', 'https://faculty.example.edu/people', 'faculty_e2e', true FROM s
        RETURNING id, school_id
      )
 INSERT INTO core.teacher_homepage_profiles(
   school_id, site_id, source_key, source_url, name, unit, position, discipline,
   email, phone, office_location, biography_html, research_html,
   supervisors, extra_fields, sections, match_reason, candidate_teacher_ids, candidate_count, present
 )
 SELECT site.school_id, site.id, 'prof-e2e-01', 'https://faculty.example.edu/people/prof-e2e-01',
        t.name, 'Mathematics Dept', 'Professor', 'Analysis',
        'prof.e2e@faculty.example.edu', '010-55551234', 'Room E2E-301',
        '<p>Official E2E biography</p>', '<p>Quantum Verification</p>',
        ARRAY['doctoral'], '[]'::jsonb, '[]'::jsonb,
        'ambiguous_catalog', ARRAY[t.id], 1, true
 FROM site, t`); err != nil {
			return err
		}
	}
	if spec == "notifications.spec.mjs" {
		// Only the retention case needs historical rows. All other notifications use live jobs.
		if _, err = p.Exec(ctx, `
 INSERT INTO identity.users(username,display_name,password_hash)
 SELECT name,name,u.password_hash FROM identity.users u,
   unnest(ARRAY['notice_author','notice_peer','notice_owner','notice_reporter','notice_history','notice_empty','notice_comment','notice_projection']) name
 WHERE u.username='member';
 INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,title_key,created_at,updated_at)
 SELECT u.id,'system','account','identity','account','account.closure_cancelled',stamp,stamp
 FROM identity.users u, (SELECT now()-i*interval '1 day' AS stamp FROM generate_series(0,100) i) history
 WHERE u.username='notice_history'`); err != nil {
			return err
		}
		if err := queueNotificationTargets(ctx, d.Runtime, root); err != nil {
			return err
		}
	}
	addr, err := freeAddresses(assigned)
	if err != nil {
		return err
	}
	web, admin := "http://"+addr[1], "http://"+addr[2]
	callback := web + "/api/v1/auth/oidc/callback"
	secret := rand.Text()
	var issuer string
	for {
		provider, err := testoidc.Start(testoidc.Config{ClientID: "browser", Secret: secret, RedirectURL: callback, Subject: "student"})
		if err != nil {
			return err
		}
		if _, used := assigned.LoadOrStore(provider.Listener.Addr().String(), true); !used {
			defer provider.Close()
			issuer = provider.URL
			break
		}
		provider.Close()
	}
	browserEnv := append(env, "DATABASE_URL="+d.Runtime,
		"STUHELPER_OIDC_ISSUER="+issuer,
		"STUHELPER_OIDC_CLIENT_ID=browser",
		"STUHELPER_OIDC_CLIENT_SECRET="+secret,
		"STUHELPER_OIDC_REDIRECT_URL="+callback,
		"STUHELPER_MOBILE_REDIRECT_URIS="+web+"/campus",
		"STUHELPER_DEV_SEED=0",
		"STUHELPER_RUNTIME_ROLE="+d.Role,
		"STUHELPER_CURSOR_KEY="+rand.Text()+rand.Text(),
		"STUHELPER_ORIGINS="+web+","+admin,
		"E2E_WEB="+web, "E2E_ADMIN="+admin, "E2E_SPEC="+spec,
		"STUHELPER_ADDR="+addr[0], "API_TARGET=http://"+addr[0])
	if spec == "visual-layout-parity.spec.mjs" {
		browserEnv = append(browserEnv, "STUHELPER_E2E_ADMIN_SUBPATH=1")
	}
	if spec == "legal-review-faq.spec.mjs" {
		browserEnv = append(browserEnv, "STUHELPER_LEGAL_MIN_READ_SECONDS=20")
	}
	local := "1"
	if spec == "sso.spec.mjs" {
		local = "0"
	}
	args := []string{"exec", "playwright", "test", "--config", "e2e/playwright.config.mjs", spec}
	if grep != "" {
		args = append(args, "--grep", grep)
	}
	runBrowser := func(extra ...string) error {
		test := exec.Command("pnpm", args...)
		test.Env = append(append(slices.Clone(browserEnv), "STUHELPER_LOCAL_AUTH="+local), extra...)
		test.Stdout, test.Stderr = os.Stdout, os.Stderr
		return test.Run()
	}
	var rotationFile, previousKey string
	switch spec {
	case "storage-encryption.spec.mjs":
		// Restart only the test servers. Keep the same database and storage,
		// so the second process must accept an actual previous-key envelope.
		oldKey, newKey := rand.Text()+rand.Text(), rand.Text()+rand.Text()
		const purposes = "STUHELPER_STORAGE_RESTRICTED_PURPOSES=resource_file"
		if err = runBrowser(purposes, "STUHELPER_STORAGE_CONTENT_KEY="+oldKey, "STUHELPER_STORAGE_CONTENT_KEYS_PREV=", "E2E_ROTATION_FILE="); err != nil {
			return err
		}
		var code string
		err = p.QueryRow(ctx, `SELECT r.short_code,f.id::text,e.key_id
 FROM core.resources r JOIN core.resource_files f ON f.version_id=r.active_version_id
 JOIN core.media_assets a ON a.id=f.media_asset_id JOIN core.storage_envelopes e ON e.blob_id=a.blob_id
 WHERE r.uploader_id=$1 AND r.title='Encrypted Analysis Notes' AND f.display_name='encrypted-notes.txt'`, memberID).Scan(&code, &rotationFile, &previousKey)
		if err != nil {
			return fmt.Errorf("previous key fixture: %w", err)
		}
		err = runBrowser(purposes, "STUHELPER_STORAGE_CONTENT_KEY="+newKey, "STUHELPER_STORAGE_CONTENT_KEYS_PREV="+oldKey,
			"E2E_ROTATION_FILE="+rotationFile, "E2E_ROTATION_CODE="+code, "E2E_PREVIOUS_KEY_ID="+previousKey)
	case "sso.spec.mjs":
		if err = runBrowser("E2E_SSO_ORIGIN=" + web); err != nil {
			return err
		}
		// A real single-origin callback for each SPA, using only the cloned
		// database and the local test identity provider.
		adminCallback := admin + "/api/v1/auth/oidc/callback"
		provider, startErr := testoidc.Start(testoidc.Config{ClientID: "browser", Secret: secret, RedirectURL: adminCallback, Subject: "operator"})
		if startErr != nil {
			return startErr
		}
		defer provider.Close()
		if _, err = p.Exec(ctx, `INSERT INTO identity.user_identities(user_id,issuer,subject)
 SELECT id,$1,'operator' FROM identity.users WHERE username='admin'`, provider.URL); err != nil {
			return err
		}
		err = runBrowser("STUHELPER_OIDC_ISSUER="+provider.URL, "STUHELPER_OIDC_REDIRECT_URL="+adminCallback, "E2E_SSO_ORIGIN="+admin)
	default:
		err = runBrowser()
	}
	if err != nil {
		return err
	}
	// Check revoked grants in every database, including specs that create temporary operators.
	var bound bool
	if err = p.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM platform.role_bindings b JOIN identity.users u ON u.id=b.user_id
 WHERE b.user_id=$1 OR u.username='queue_reviewer')`, memberID).Scan(&bound); err != nil {
		return err
	}
	if bound {
		return errors.New("member or reviewer retained a role binding")
	}
	// Filtered runs do not produce the complete spec's audit trail.
	if grep != "" {
		return nil
	}
	if spec == "resources.spec.mjs" || spec == "storage-encryption.spec.mjs" {
		title, versions := "Calculus workbook", 2
		if spec == "storage-encryption.spec.mjs" {
			title, versions = "Encrypted Analysis Notes", 1
		}
		var confirmed int
		err = p.QueryRow(ctx, `SELECT count(*) FROM core.resource_versions v
 JOIN core.resources r ON r.id=v.resource_id
 JOIN platform.legal_document_versions l ON l.slug='upload-license' AND l.status='published'
   AND l.version=v.upload_license_version AND l.publication_digest=v.upload_license_digest
 WHERE r.uploader_id=$1 AND r.title=$2 AND v.origin_kind='original' AND v.upload_license_confirmed_at IS NOT NULL`,
			memberID, title).Scan(&confirmed)
		if err != nil {
			return err
		}
		if confirmed != versions {
			return fmt.Errorf("confirmed upload licenses: got %d versions, want %d", confirmed, versions)
		}
		log.Printf("PG18 confirmed upload license evidence for %d version(s)", confirmed)
	}
	switch spec {
	case "legal-review-faq.spec.mjs":
		var accepted int
		err = p.QueryRow(ctx, `SELECT count(DISTINCT c.version) FROM identity.legal_consents c
 JOIN platform.legal_document_versions d ON d.slug=c.document_key AND c.version=d.version AND c.digest=d.publication_digest
 WHERE c.user_id=$1 AND c.document_key='terms' AND c.version IN ('v2026-01','v2026-02')`, memberID).Scan(&accepted)
		if err != nil {
			return err
		}
		if accepted != 2 {
			return errors.New("missing old or new terms acceptance with matching digest")
		}
	case "wiki.spec.mjs":
		var audited bool
		err = p.QueryRow(ctx, `SELECT count(*)=4 AND count(DISTINCT action)=4
FROM platform.audit_logs WHERE action IN ('wiki.hide','wiki.restore','wiki.suppress','wiki.history.read')
 AND school='east' AND module='wiki' AND reason <> ''`).Scan(&audited)
		if err != nil {
			return err
		}
		if !audited {
			return errors.New("missing wiki governance or restricted history audit")
		}
		log.Print("PG18 confirmed Wiki visibility, suppression and restricted history audit")
	case "reviews-moderation.spec.mjs":
		// The audit records what the operator actually chose, before the
		// decision history applies its fallback to the reported category.
		var separate bool
		err = p.QueryRow(ctx, `SELECT EXISTS (
 SELECT FROM platform.moderation_tasks t JOIN platform.audit_logs a ON a.target_id=t.id::text
 WHERE a.target_type='moderation_task' AND t.category='spam' AND t.reason='Lab report check'
 AND a.reason='Report lacks evidence' AND a.after_value->>'action'='reject'
 AND a.after_value->>'category'='')`).Scan(&separate)
		if err != nil {
			return err
		}
		if !separate {
			return errors.New("missing uncategorized decision audit for the spam report")
		}
		log.Print("PG18 confirmed original report category and empty operator selection")
	case "multi-client-session.spec.mjs":
		var complete bool
		err = p.QueryRow(ctx, `SELECT EXISTS (
 SELECT FROM identity.auth_exchange_codes c JOIN identity.sessions s ON c.user_id=s.user_id
 JOIN identity.user_identities i ON i.user_id=c.user_id
 WHERE c.used_at IS NOT NULL AND c.purpose='oidc_mobile' AND c.client_kind='native'
 AND i.issuer=$1 AND i.subject='student' AND s.auth_kind='bearer' AND s.revoked_at IS NOT NULL
 AND s.device_label='E2E phone' AND NOT EXISTS(SELECT FROM identity.sessions active
 WHERE active.user_id=c.user_id AND active.auth_kind='bearer' AND active.revoked_at IS NULL))`, issuer).Scan(&complete)
		if err != nil {
			return err
		}
		if !complete {
			return errors.New("missing consumed mobile code or revoked bearer session")
		}
		log.Print("PG18 confirmed mobile code consumption and remote session revocation")
	case "mobile-triage.spec.mjs":
		var complete bool
		err = p.QueryRow(ctx, `SELECT EXISTS(SELECT FROM platform.audit_logs WHERE action='community.author.read' AND reason='Triage audit')
 AND EXISTS(SELECT FROM platform.audit_logs WHERE action='community.moderate')
 AND EXISTS(SELECT FROM platform.moderation_decisions WHERE reason='Triage decision')`).Scan(&complete)
		if err != nil {
			return err
		}
		if !complete {
			return errors.New("missing triage decision, direct moderation or author audit")
		}
		log.Print("PG18 confirmed triage, anonymous lookup and direct moderation audit")
	case "auth-profile.spec.mjs":
		var profile, policy, access, revoked bool
		err = p.QueryRow(ctx, `SELECT
 EXISTS(SELECT FROM identity.users u
   JOIN identity.user_identities i ON i.user_id=u.id
   JOIN identity.legal_consents c ON c.user_id=u.id
   WHERE i.issuer=$1 AND i.subject='student' AND u.username='alice_stu'
   AND c.document_key='terms' AND c.version='v2026-01'
   AND EXISTS(SELECT FROM identity.legal_consents p WHERE p.user_id=u.id AND p.document_key='privacy' AND p.version='v2026-01')
   AND u.display_name='Alice A.' AND u.bio='Field notes' AND u.preferred_school='East'
   AND u.preferred_locale='fr-FR' AND u.avatar_url='https://example.org/new.png'
   AND u.privacy_settings->>'show_avatar'='false' AND u.status='active'
   AND u.username_changed_at IS NULL
   AND u.closure_requested_at IS NULL AND u.closure_effective_at IS NULL),
 EXISTS(SELECT FROM platform.policies p JOIN platform.audit_logs a ON a.actor_id=p.updated_by
   WHERE p.key='reviews.default_moderation_mode' AND p.scope_school='east' AND p.value='"pending"'::jsonb
   AND a.action='policy.update' AND a.target_id='east:'||p.key AND a.after_value=p.value
   AND a.school='east' AND a.reason='Semester review' AND a.actor_id=$2::uuid),
 EXISTS(SELECT FROM platform.roles r
   JOIN platform.audit_logs created ON created.target_id=r.id::text AND created.action='role.create'
   JOIN platform.audit_logs bound ON bound.after_value->>'role_id'=r.id::text AND bound.action='binding.create'
   JOIN platform.audit_logs removed ON removed.target_id=bound.target_id AND removed.action='binding.delete'
   WHERE r.code='review_lead' AND created.reason='' AND bound.reason='' AND removed.reason=''
   AND bound.after_value->>'user_id'=$2::uuid::text AND removed.before_value=bound.after_value
   AND bound.school='east' AND bound.campus='*' AND bound.module='*' AND bound.group_id='*'
   AND NOT EXISTS(SELECT FROM platform.role_bindings b WHERE b.user_id=$2::uuid)
   AND EXISTS(SELECT FROM platform.audit_logs WHERE action='binding.delete'
     AND school='east' AND campus='north' AND module='reviews' AND group_id='g1')
   AND EXISTS(SELECT FROM platform.audit_logs grant_log
     JOIN platform.audit_logs revoke_log ON grant_log.target_id=revoke_log.target_id
     WHERE grant_log.action='binding.create' AND grant_log.actor_id=$2::uuid AND grant_log.reason='Delegate reader'
     AND revoke_log.action='binding.delete' AND revoke_log.actor_id=$2::uuid AND revoke_log.reason='Revoke reader'
     AND grant_log.school='east' AND grant_log.campus='north' AND grant_log.module='reviews' AND grant_log.group_id='g2')),
 EXISTS(SELECT FROM identity.sessions WHERE user_id=$2::uuid AND revoked_at IS NOT NULL)`,
			issuer, memberID).Scan(&profile, &policy, &access, &revoked)
		if err != nil {
			return err
		}
		if !profile || !policy || !access || !revoked {
			log.Printf("profile=%t policy=%t access=%t revoked=%t", profile, policy, access, revoked)
			return errors.New("incomplete browser test records")
		}
		log.Print("PG18 confirmed OIDC identity, consent, profile, closure cancellation, policy, role, bindings, audit and revocation")
	case "catalog-search.spec.mjs":
		var catalog bool
		err = p.QueryRow(ctx, `SELECT EXISTS (
   SELECT FROM core.schools s
   JOIN core.campuses p ON p.school_id=s.id AND p.slug='harbor'
   JOIN core.departments d ON d.school_id=s.id AND d.name='Navigation'
   JOIN core.courses c ON c.school_id=s.id AND c.campus_id=p.id AND c.department_id=d.id
   JOIN core.courses target ON c.canonical_id=target.id AND target.school_id=s.id
   JOIN platform.audit_logs campus ON campus.school=s.slug AND campus.action='catalog.campus.create'
     AND campus.target_id=p.slug AND campus.reason='Add Harbor'
   JOIN platform.audit_logs dept ON dept.school=s.slug AND dept.action='catalog.department.create'
     AND dept.target_id=d.id::text AND dept.reason='Add Navigation'
   JOIN platform.audit_logs merged ON merged.school=s.slug AND merged.action='catalog.course.merge'
     AND merged.target_id=c.id::text AND merged.reason='Merge duplicate'
     AND merged.before_value #>> '{source,revision}'='3'
     AND merged.before_value #>> '{target,revision}'='1'
     AND merged.after_value #>> '{target,id}'=target.id::text
   WHERE s.slug='east' AND c.course_code='SEA101' AND c.status='merged' AND c.revision=4
     AND target.course_code='SEA102' AND target.status='active' AND target.revision=2
     AND 'SEA101'=ANY(target.former_codes) AND 'Sailing Fundamentals'=ANY(target.former_names)
 )`).Scan(&catalog)
		if err != nil {
			return err
		}
		if !catalog {
			return errors.New("missing catalog merge, structure or audit records")
		}
		log.Print("PG18 confirmed catalog revisions, canonical reference, former codes and audit records")
	case "schedule-teacher-homepage.spec.mjs":
		var ok, hidden bool
		err = p.QueryRow(ctx, `SELECT
 EXISTS(SELECT FROM core.timetables tb JOIN core.schools s ON s.id=tb.school_id WHERE s.slug='east' AND jsonb_array_length(tb.periods) >= 2)
 AND EXISTS(SELECT FROM core.term_courses tc JOIN core.course_classes cc ON cc.term_course_id=tc.id WHERE cc.class_code='01' AND cc.name='Section A')
 AND EXISTS(SELECT FROM core.user_enrollments e WHERE e.user_id=$1::uuid AND e.source='manual')
 AND EXISTS(SELECT FROM core.reviews r WHERE r.author_id=$1::uuid AND r.enrollment_status='unknown' AND NOT r.enrollment_verified AND r.title='E2E Schedule Review')
 AND EXISTS(SELECT FROM core.teacher_homepage_match_decisions d WHERE d.action='bind')
 AND EXISTS(SELECT FROM core.teacher_homepage_controls c WHERE c.page_visibility='hidden' AND c.override_photo_asset_id IS NOT NULL)
 AND EXISTS(SELECT FROM platform.audit_logs WHERE action='catalog.timetable.put')
 AND EXISTS(SELECT FROM platform.audit_logs WHERE action='catalog.offering.create')
 AND EXISTS(SELECT FROM platform.audit_logs WHERE action='catalog.class.create')
 AND EXISTS(SELECT FROM platform.audit_logs WHERE action='teacher_homepage.match.decide')
 AND EXISTS(SELECT FROM platform.audit_logs WHERE action='teacher_homepage.controls.put'),
 EXISTS(SELECT FROM platform.moderation_decisions md JOIN platform.moderation_tasks mt ON mt.id=md.task_id
   WHERE mt.content_kind='teacher_homepage_complaint' AND mt.reporter_id=$1::uuid
   AND mt.state='decided' AND mt.decision_action='hide' AND md.action='hide'
   AND md.reason='Confirmed E2E homepage complaint')`, memberID).Scan(&ok, &hidden)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("missing R1b schedule/homepage E2E database or audit records")
		}
		if !hidden {
			return errors.New("missing R1b teacher homepage complaint hide decision")
		}
		log.Print("PG18 confirmed R1b timetable, offerings, enrollment, review status, homepage governance, complaint hide and audit logs")
	case "groups.spec.mjs":
		var ok bool
		err = p.QueryRow(ctx, `SELECT EXISTS (
   SELECT FROM core.groups g
   JOIN core.group_announcements a ON a.group_id=g.id AND a.title='Kickoff Meeting' AND a.pinned=true
   JOIN core.group_invites i ON i.group_id=g.id AND i.used_count=1
   JOIN platform.audit_logs l ON l.action='groups.moderate' AND l.target_type='group' AND l.target_id=g.id::text AND l.group_id=g.id::text
   WHERE g.name='Distributed Systems Lab' AND g.state='hidden' AND g.member_count=2
 )`).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("missing group E2E database or audit records")
		}
		log.Print("PG18 confirmed group creation, pinned announcement, invite join, and 4D-scoped moderation audit")
	case "storage-encryption.spec.mjs":
		var ok bool
		var objKey string
		err = p.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM platform.audit_logs log WHERE log.action='storage.keys.rewrap' AND log.reason='E2E scheduled KEK rotation'
 AND log.after_value->>'active_key_id'=e.key_id AND (log.after_value->>'rewrapped')::int=1
 AND (log.after_value->>'remaining')::int=0),b.object_key
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id
 JOIN core.media_blobs b ON b.id=a.blob_id JOIN core.storage_envelopes e ON e.blob_id=b.id
 JOIN core.storage_replicas r ON r.blob_id=b.id AND r.pool_kind='primary' AND r.state='healthy'
 WHERE f.id=$1 AND e.key_id<>$2 AND b.protection_class='restricted' AND b.state='ready' AND b.size_bytes=1310720
 AND b.stored_size_bytes=48+b.size_bytes+((b.size_bytes-1)/1048576+1)*16`, rotationFile, previousKey).Scan(&ok, &objKey)
		if err != nil {
			return err
		}
		if !ok || objKey == "" {
			return errors.New("missing R5a restricted envelope, primary replica, or rewrap audit records")
		}
		raw, err := os.ReadFile(filepath.Join(root, objKey))
		if err != nil || len(raw) < 48 || string(raw[:4]) != "SHCE" {
			return fmt.Errorf("on-disk object is not SHCE v1 ciphertext: err=%v len=%d", err, len(raw))
		}
		log.Print("PG18 & disk confirmed SHCE v1 restricted blob, envelope, primary replica, and KEK rewrap audit")
	}
	return nil
}

// Exercise the public producer, River worker and live catalog projection.
// Neither a teacher verification provider nor a client route for campus_notice
// is installed in the standalone server.
func queueNotificationTargets(ctx context.Context, runtime, root string) error {
	p, err := app.Open(ctx, runtime)
	if err != nil {
		return err
	}
	defer p.Close()
	api, err := app.New().Build(app.Config{StorageRoot: root, CursorKey: rand.Text() + rand.Text()}, p)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		var owner, teacher string
		if err := tx.QueryRow(ctx, `SELECT u.id::text,t.id::text
 FROM identity.users u CROSS JOIN core.visible_teachers t
 WHERE u.username='notice_projection' AND t.school_slug='east' ORDER BY t.id LIMIT 1`).Scan(&owner, &teacher); err != nil {
			return err
		}
		for _, event := range []app.NotificationEvent{
			{OwnerID: owner, SourceModule: "teacher_homepage", TargetKind: "teacher_homepage", TargetID: teacher, TitleKey: "teacher_homepage.request_approved"},
			{OwnerID: owner, SourceModule: "campus", TargetKind: "campus_notice", TargetID: teacher, TitleKey: "content.approved"},
		} {
			if err := api.NotifyTx(ctx, tx, event); err != nil {
				return err
			}
		}
		return nil
	})
}

func seedWiki(ctx context.Context, runtime, root, actor string) error {
	pool, err := app.Open(ctx, runtime)
	if err != nil {
		return err
	}
	defer pool.Close()
	api, err := app.New().Build(app.Config{
		Origins: "http://127.0.0.1", StorageRoot: root, CursorKey: rand.Text() + rand.Text(),
	}, pool)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 24, 16))); err != nil {
		return err
	}
	stats, err := app.ImportWikiSnapshot(ctx, api, app.WikiSnapshotInput{
		SchoolSlug: "east", ActorID: actor, Reason: "Wiki browser fixture", MarkChecked: true,
		Sections: []app.WikiImportSection{
			{Slug: "services", Names: map[string]string{"zh-CN": "校园服务", "en-US": "Services"}},
			{Slug: "reading", Names: map[string]string{"zh-CN": "阅读空间", "en-US": "Reading"}},
		},
		Images: map[string]app.WikiImportImage{"map.png": {Filename: "map.png", Data: buf.Bytes()}},
		Pages: []app.WikiImportPage{
			{SourceKey: "root", SourcePath: "guide.md", Title: "校园服务手册", Slug: "services",
				SectionSlug: "services", Summary: "汇总校园服务", Markdown: "# 服务总览\n\n[查看阅览室](room.md#开放时间)"},
			{SourceKey: "child", SourcePath: "room.md", Title: "阅览室指南", Slug: "reading-room",
				SectionSlug: "reading", CampusSlug: "main", ParentSourceKey: "root", Summary: "更新开放时间",
				Markdown: `# 入馆须知

- 携带借阅凭证 ![入口示意图](map.png)

## 开放时间

| 日期 | 时段 |
| --- | :---: |
| 工作日 | 上午<br>下午 |

<script>alert(1)</script>

[返回服务目录](guide.md) · [更多说明](faq.md)
`},
			{SourceKey: "related", SourcePath: "faq.md", Title: "借阅常见问题", Slug: "faq",
				SectionSlug: "reading", Summary: "补充常见问题", Markdown: "[开放时间](room.md#开放时间)"},
		},
	})
	if err != nil {
		return err
	}
	if stats.PagesCreated != 3 || stats.CrossSectionParentEdges != 1 || stats.PageImageAssets != 1 || stats.TableLineBreaks != 1 || stats.LinksCreated != 4 {
		return fmt.Errorf("incomplete wiki fixture: %+v", stats)
	}
	return nil
}
