// Command e2e provisions a disposable PG18 database for the browser suite.
package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"

	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	root, err := os.MkdirTemp("", "stuhelper-e2e-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	if err = os.Setenv("STUHELPER_STORAGE_ROOT", root); err != nil {
		return err
	}
	ctx := context.Background()
	d, stop, err := testpg.Start(ctx)
	if err != nil {
		return err
	}
	defer stop()
	cmd := func(sub string) *exec.Cmd {
		c := exec.Command("bin/server", sub)
		c.Env = append(os.Environ(), "DATABASE_URL="+d.Owner, "STUHELPER_DEV_SEED=1", "STUHELPER_ORIGINS=http://127.0.0.1:4311,http://127.0.0.1:4312", "STUHELPER_RUNTIME_ROLE="+d.Role)
		c.Stderr = os.Stderr
		return c
	}
	if err = cmd("migrate").Run(); err != nil {
		return err
	}
	sql, err := cmd("print-grants").Output()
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
	// Separate inboxes keep the River assertions independent of previous moderation tests.
	// Only the retention case needs historical rows. All other notifications use live jobs.
	if _, err = p.Exec(ctx, `
 INSERT INTO identity.users(username,display_name,password_hash)
 SELECT name,name,u.password_hash FROM identity.users u,
   unnest(ARRAY['notice_author','notice_peer','notice_owner','notice_reporter','notice_history','notice_empty','notice_comment']) name
 WHERE u.username='member';
 INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,title_key,created_at,updated_at)
 SELECT u.id,'system','account','identity','account','account.closure_cancelled',stamp,stamp
 FROM identity.users u, (SELECT now()-i*interval '1 day' AS stamp FROM generate_series(0,100) i) history
 WHERE u.username='notice_history'`); err != nil {
		return err
	}
	secret := rand.Text()
	provider, err := startProvider(secret)
	if err != nil {
		return err
	}
	defer provider.Close()
	browserEnv := append(os.Environ(), "DATABASE_URL="+d.Runtime,
		"STUHELPER_OIDC_ISSUER="+provider.URL,
		"STUHELPER_OIDC_CLIENT_ID=browser",
		"STUHELPER_OIDC_CLIENT_SECRET="+secret,
		"STUHELPER_OIDC_REDIRECT_URL="+callback,
		"STUHELPER_DEV_SEED=0",
		"STUHELPER_RUNTIME_ROLE="+d.Role,
		"STUHELPER_CURSOR_KEY="+rand.Text()+rand.Text(),
		"STUHELPER_ORIGINS=http://127.0.0.1:4311,http://127.0.0.1:4312",
		"STUHELPER_ADDR=127.0.0.1:4310", "API_TARGET=http://127.0.0.1:4310")
	for _, local := range []string{"1", "0"} {
		test := exec.Command("pnpm", "exec", "playwright", "test", "--config", "e2e/playwright.config.mjs")
		test.Env = append(browserEnv, "STUHELPER_LOCAL_AUTH="+local)
		test.Stdout, test.Stderr = os.Stdout, os.Stderr
		if err = test.Run(); err != nil {
			return err
		}
	}
	var profile, policy, access, revoked bool
	err = p.QueryRow(ctx, `SELECT
 EXISTS(SELECT FROM identity.users u
   JOIN identity.user_identities i ON i.user_id=u.id
   JOIN identity.legal_consents c ON c.user_id=u.id
   WHERE i.issuer=$1 AND i.subject='student' AND u.username='alice_next'
   AND c.document_key='terms' AND c.version='2026-01'
   AND u.display_name='Alice A.' AND u.bio='Field notes' AND u.preferred_school='East'
   AND u.preferred_locale='fr-FR' AND u.avatar_url='https://example.org/new.png'
   AND u.privacy_settings->>'show_avatar'='false' AND u.status='active'
   AND u.username_changed_at IS NOT NULL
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
		provider.URL, memberID).Scan(&profile, &policy, &access, &revoked)
	if err != nil {
		return err
	}
	if !profile || !policy || !access || !revoked {
		log.Printf("profile=%t policy=%t access=%t revoked=%t", profile, policy, access, revoked)
		return errors.New("incomplete browser test records")
	}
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
	log.Print("PG18 confirmed OIDC identity, consent, profile, closure cancellation, policy, role, bindings, audit and revocation")
	return nil
}

const callback = "http://127.0.0.1:4311/api/v1/auth/oidc/callback"

// The isolated provider has one pre-authenticated synthetic student. The real
// server still performs discovery, code exchange, PKCE and ID token verification.
func startProvider(secret string) (*httptest.Server, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	send := func(w http.ResponseWriter, data any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(data); err != nil {
			log.Print(err)
		}
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		send(w, map[string]any{"issuer": srv.URL, "authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/keys",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"scopes_supported": []string{"openid", "profile"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
			"id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		send(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "RS256", Use: "sig"}}})
	})
	var codes sync.Map
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != "browser" || q.Get("scope") != "openid profile" || q.Get("redirect_uri") != callback ||
			q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
			q.Get("nonce") == "" || q.Get("state") == "" {
			http.Error(w, "invalid_request", http.StatusBadRequest)
			return
		}
		code := rand.Text()
		codes.Store(code, q)
		http.Redirect(w, r, callback+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, pass, ok := r.BasicAuth()
		if !ok || id != "browser" || pass != secret {
			http.Error(w, "invalid_client", http.StatusUnauthorized)
			return
		}
		value, found := codes.LoadAndDelete(r.PostFormValue("code"))
		verifier := r.PostFormValue("code_verifier")
		if !found || r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("redirect_uri") != callback ||
			verifier == "" || oauth2.S256ChallengeFromVerifier(verifier) != value.(url.Values).Get("code_challenge") {
			http.Error(w, "invalid_grant", http.StatusBadRequest)
			return
		}
		claims := map[string]any{
			"iss": srv.URL, "sub": "student", "aud": id, "nonce": value.(url.Values).Get("nonce"),
			"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
			"preferred_username": "alice_stu", "name": "Alice Student", "picture": "https://example.org/alice.png",
		}
		raw, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			http.Error(w, "signing failed", http.StatusInternalServerError)
			return
		}
		send(w, map[string]any{"token_type": "Bearer", "access_token": rand.Text(), "expires_in": 60, "id_token": raw})
	})
	return srv, nil
}
