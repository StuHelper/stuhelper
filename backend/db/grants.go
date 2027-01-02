package db

import (
	"context"
	"embed"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var Migrations embed.FS

var Schemas = []string{"core", "identity", "billing", "guard", "platform"}

// TRIGGER entries describe a schema.table.trigger and the required trigger
// function in Rights. They are checked in pg_trigger and grant no runtime DDL.
type GrantSpec struct{ Kind, Object, Rights string }

const write = "SELECT, INSERT, UPDATE, DELETE"

var Grants = []GrantSpec{
	{"TRIGGER", "core.media_assets.media_asset_retained", "core.check_media_hold()"},
	{"TRIGGER", "core.media_blobs.media_blob_retained", "core.check_media_hold()"},
	{"TRIGGER", "core.media_blobs.media_blob_claim", "core.check_media_hold()"},
	{"TRIGGER", "core.media_assets.media_release", "core.check_media_hold()"},
	{"TRIGGER", "core.media_hold_assets.media_pin", "core.check_media_hold()"},
	{"TRIGGER", "core.media_holds.media_hold_immutable", "core.check_media_hold()"},
	{"TRIGGER", "core.reviews.review_identity", "core.assign_review_identity()"},
	{"TRIGGER", "core.review_teachers.teacher_courses_insert", "core.sync_teacher_courses()"},
	{"TRIGGER", "core.review_teachers.teacher_courses_delete", "core.sync_teacher_courses()"},
	{"TRIGGER", "core.reviews.teacher_courses_update", "core.sync_teacher_courses()"},
	{"TABLE", "core.media_holds", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.media_hold_assets", "SELECT, INSERT"},
	{"TABLE", "core.active_media_holds", "SELECT"},
	{"FUNCTION", "core.check_media_hold()", ""},
	{"TABLE", "core.review_thread_identities", "SELECT, INSERT"},
	{"FUNCTION", "core.assign_review_identity()", ""},
	{"TABLE", "core.review_teacher_course_stats", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.teacher_course_means", "SELECT"},
	{"FUNCTION", "core.sync_teacher_courses()", ""},
	{"TABLE", "core.review_presentation_settings", "SELECT, INSERT, UPDATE"},
	{"TABLE", "identity.session_grants", write},
	{"TABLE", "identity.login_intents", write},
	{"TABLE", "identity.provider_fences", write},
	{"FUNCTION", "identity.end_session_grant()", ""},
	{"TABLE", "core.storage_intake", "SELECT, UPDATE"},
	{"TABLE", "core.catalog_import_runs", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.homepage_body_quota", "SELECT, UPDATE"},
	{"TABLE", "core.homepage_body_digests", write},
	{"TABLE", "core.homepage_body_pins", write},
	{"TABLE", "core.directory_editions", write},
	{"TABLE", "core.catalog_directory_policies", write},
	{"TABLE", "core.catalog_sports_projects", write},
	{"TABLE", "core.catalog_sports_codes", write},
	{"TABLE", "core.directory_courses", write},
	{"TABLE", "core.directory_teachers", write},
	{"TABLE", "core.directory_variants", write},
	{"TABLE", "core.teaching_history", write},
	{"TABLE", "core.public_addresses", write},
	{"TABLE", "core.directory_links", "SELECT"},
	{"TABLE", "core.directory_categories", "SELECT"},
	{"TABLE", "core.directory_homepages", "SELECT"},
	{"TABLE", "core.effective_class_assignments", "SELECT"},
	{"SEQUENCE", "core.directory_editions_edition_id_seq", "USAGE, SELECT"},
	{"FUNCTION", "core.analyze_directory_projection()", "EXECUTE"},
	{"FUNCTION", "core.term_order(text)", "EXECUTE"},
	{"TABLE", "core.visible_courses", "SELECT"},
	{"TABLE", "core.visible_teachers", "SELECT"},
	{"TABLE", "core.visible_resources", "SELECT"},
	{"TABLE", "core.visible_community_posts", "SELECT"},
	{"TABLE", "core.visible_groups", "SELECT"},
	{"TABLE", "core.visible_reviews", "SELECT"},
	{"TABLE", "core.visible_targets", "SELECT"},
	{"TABLE", "core.visible_wiki_pages", "SELECT"},
	{"TABLE", "core.visible_wiki_revisions", "SELECT"},
	{"TABLE", "core.visible_wiki_search", "SELECT"},
	{"TABLE", "core.visible_wiki_evidence", "SELECT"},
	{"TABLE", "core.wiki_revisions", "SELECT, INSERT"},
	{"TABLE", "core.wiki_revision_images", "SELECT, INSERT"},
	{"TABLE", "core.wiki_import_items", "SELECT, INSERT"},
	{"TABLE", "core.wiki_sections", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.wiki_pages", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.wiki_controls", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.wiki_credits", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.wiki_submissions", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.wiki_images", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.wiki_draft_images", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.wiki_submission_images", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.wiki_links", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.wiki_drafts", write},
	{"TABLE", "core.wiki_search", write},
	{"TABLE", "core.groups", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.group_members", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.group_join_requests", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.group_invites", "SELECT, INSERT, UPDATE, DELETE"},
	{"TABLE", "core.group_announcements", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.review_target_stats", "SELECT, INSERT, UPDATE"},
	{"FUNCTION", "core.init_review_target_stats()", ""},
	{"FUNCTION", "core.sync_review_target_stats()", ""},
	{"FUNCTION", "core.community_link_available(uuid,text,uuid,boolean)", "EXECUTE"},
	{"TABLE", "core.community_posts", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.community_comments", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.community_post_images", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.community_post_likes", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.favorite_folders", write},
	{"TABLE", "core.favorite_items", write},
	{"TABLE", "core.notifications", write},
	{"TABLE", "core.notification_preferences", write},
	{"TABLE", "core.notification_dedup", "SELECT, INSERT, DELETE"},
	{"FUNCTION", "core.join_text(text[])", "EXECUTE"},
	{"TABLE", "core.media_blobs", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.storage_envelopes", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.storage_replicas", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.media_assets", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.media_uploads", write},
	{"TABLE", "core.resource_categories", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.resource_directories", write},
	{"TABLE", "core.resource_versions", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.resources", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.resource_files", write},
	{"TABLE", "core.resource_packages", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.schools", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.campuses", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.departments", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.course_categories", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.course_natures", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.courses", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.teachers", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.course_teachers", write},
	{"TABLE", "core.terms", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.reviews", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.review_teachers", "SELECT, INSERT, DELETE"},
	{"TABLE", "core.review_appends", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.review_drafts", write},
	{"TABLE", "core.review_votes", write},
	{"TABLE", "core.review_teacher_notes", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.review_histories", "SELECT, INSERT"},
	{"TABLE", "core.search_heat_settings", "SELECT, UPDATE"},
	{"TABLE", "core.target_daily_activity", write},
	{"TABLE", "core.popular_rankings", write},
	{"TABLE", "core.recent_courses", write},
	{"TABLE", "core.timetables", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.term_courses", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.course_classes", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.class_assignments", write},
	{"TABLE", "core.class_schedules", write},
	{"TABLE", "core.user_enrollments", write},
	{"TABLE", "core.enrollment_snapshots", write},
	{"TABLE", "core.teacher_homepage_sites", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.teacher_homepage_allowlists", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.teacher_homepage_profiles", write},
	{"FUNCTION", "core.check_teacher_homepage_photo_exclusion()", ""},
	{"TABLE", "core.teacher_homepage_body_assets", write},
	{"TABLE", "core.teacher_homepage_match_decisions", write},
	{"TABLE", "core.teacher_homepage_controls", "SELECT, INSERT, UPDATE"},
	{"TABLE", "core.teacher_homepage_refresh_runs", write},
	{"TABLE", "core.teacher_homepage_request_assets", "SELECT, INSERT, DELETE"},
	{"TABLE", "platform.moderation_rules", write},
	{"TABLE", "platform.moderation_terms", write},
	{"TABLE", "platform.moderation_appeal_messages", "SELECT, INSERT"},
	{"TABLE", "platform.moderation_tasks", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.moderation_decisions", "SELECT, INSERT"},
	{"FUNCTION", "core.search_tokens(text[])", "EXECUTE"},
	{"FUNCTION", "core.search_query_tokens(text[])", "EXECUTE"},
	{"TABLE", "identity.users", "SELECT, INSERT, UPDATE"},
	{"TABLE", "identity.profile_screening_settings", "SELECT, UPDATE"},
	{"TABLE", "identity.user_identities", "SELECT, INSERT, DELETE"},
	{"TABLE", "identity.legal_consents", "SELECT, INSERT, DELETE"},
	{"TABLE", "identity.legal_reading_attempts", write},
	{"TABLE", "identity.legal_reading_confirmations", write},
	{"TABLE", "identity.legal_consent_archive", write},
	{"TABLE", "platform.legal_documents", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.legal_document_versions", write},
	{"FUNCTION", "platform.protect_legal_document_version()", ""},
	{"TABLE", "platform.legal_variables", write},
	{"TABLE", "platform.roles", write},
	{"TABLE", "platform.role_permissions", "SELECT, INSERT, DELETE"},
	{"TABLE", "platform.role_bindings", "SELECT, INSERT, DELETE"},
	{"TABLE", "identity.sessions", write},
	{"TABLE", "identity.auth_exchange_codes", write},
	{"TABLE", "platform.policies", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.audit_logs", "SELECT, INSERT"},
	{"TABLE", "platform.idempotency_replays", write},
	{"TABLE", "platform.oauth_apps", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.oauth_user_grants", write},
	{"TABLE", "platform.oauth_codes", write},
	{"TABLE", "platform.oauth_pkce", "SELECT, INSERT, DELETE"},
	{"TABLE", "platform.oauth_pkce_challenges", write},
	{"TABLE", "platform.oauth_tokens", write},
	{"TABLE", "platform.oauth_webhooks", write},
	{"TABLE", "platform.oauth_webhook_deliveries", write},
	{"TABLE", "platform.oauth_daily_quotas", write},
	{"TABLE", "platform.oauth_deletion_notices", write},
	{"TABLE", "platform.feedback_tickets", write},
	{"TABLE", "platform.feedback_messages", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.feedback_attachments", "SELECT, INSERT, DELETE"},
	{"TABLE", "platform.river_job", write},
	{"TABLE", "platform.river_leader", write},
	{"TABLE", "platform.river_queue", write},
	{"TABLE", "platform.river_notification", write},
	{"TABLE", "platform.river_migration", "SELECT"},
	{"SEQUENCE", "platform.river_job_id_seq", "USAGE, SELECT"},
	{"SEQUENCE", "platform.river_notification_id_seq", "USAGE, SELECT"},
	{"FUNCTION", "platform.river_job_state_in_bitmask(bit,platform.river_job_state)", "EXECUTE"},
}

// PrintExtensionGrants prints the minimal extensions-schema grants for split-owner deployments.
func PrintExtensionGrants(role string) string {
	who := pgx.Identifier{role}.Sanitize()
	return fmt.Sprintf(`BEGIN;
REVOKE ALL ON SCHEMA extensions FROM PUBLIC, %[1]s;
GRANT USAGE ON SCHEMA extensions TO %[1]s;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA extensions FROM PUBLIC, %[1]s;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA extensions TO %[1]s;
COMMIT;
`, who)
}

func PrintGrants(role string, extra ...GrantSpec) string {
	var b strings.Builder
	who := pgx.Identifier{role}.Sanitize()
	b.WriteString("BEGIN;\n")
	b.WriteString("ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;\n")
	fmt.Fprintf(&b, `REVOKE ALL ON SCHEMA extensions FROM PUBLIC, %[1]s;
GRANT USAGE ON SCHEMA extensions TO %[1]s;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA extensions FROM PUBLIC, %[1]s;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA extensions TO %[1]s;
`, who)
	for _, s := range Schemas {
		fmt.Fprintf(&b, "REVOKE ALL ON SCHEMA %s FROM PUBLIC, %s;\nGRANT USAGE ON SCHEMA %s TO %s;\n", s, who, s, who)
		for _, kind := range []string{"TABLES", "SEQUENCES", "FUNCTIONS"} {
			fmt.Fprintf(&b, "REVOKE ALL ON ALL %s IN SCHEMA %s FROM PUBLIC, %s;\n", kind, s, who)
			fmt.Fprintf(&b, "ALTER DEFAULT PRIVILEGES IN SCHEMA %s REVOKE ALL ON %s FROM PUBLIC, %s;\n", s, kind, who)
		}
	}
	seen := map[string]bool{}
	for _, g := range slices.Concat(Grants, extra) {
		if g.Kind == "TRIGGER" {
			continue
		}
		k := g.Kind + "\x00" + g.Object
		if seen[k] {
			panic("duplicate grant specification: " + g.Kind + " " + g.Object)
		}
		seen[k] = true
		if g.Rights == "" {
			continue
		}
		fmt.Fprintf(&b, "GRANT %s ON %s %s TO %s;\n", g.Rights, g.Kind, g.Object, who)
	}
	b.WriteString("COMMIT;\n")
	return b.String()
}

func isColumnPrivilege(right string) bool {
	switch right {
	case "SELECT", "INSERT", "UPDATE", "REFERENCES":
		return true
	}
	return false
}

func hasGrantRight(rights, want string) bool {
	for token := range strings.SplitSeq(rights, ",") {
		if strings.TrimSpace(token) == want {
			return true
		}
	}
	return false
}

// VerifyCatalog audits every migrated relation, sequence, and function in Schemas against Grants + extra.
func VerifyCatalog(ctx context.Context, runtime *pgxpool.Pool, role string, extra ...GrantSpec) error {
	var ok bool
	err := runtime.QueryRow(ctx, `SELECT NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole
 AND NOT rolbypassrls AND NOT rolreplication AND rolname=$1
 AND (SELECT count(*) FROM pg_namespace WHERE nspname=ANY($2))=5
 FROM pg_roles WHERE rolname=current_user`, role, Schemas).Scan(&ok)
	if err != nil || !ok {
		return fmt.Errorf("unexpected runtime role %q: %w", role, err)
	}
	for _, schema := range slices.Concat(Schemas, []string{"extensions"}) {
		err = runtime.QueryRow(ctx, `SELECT nspowner <> current_user::regrole
   AND has_schema_privilege(oid,'USAGE') AND NOT has_schema_privilege(oid,'CREATE')
   FROM pg_namespace WHERE nspname=$1`, schema).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("schema privilege mismatch on %s", schema)
		}
	}
	var publicCount int
	err = runtime.QueryRow(ctx, `WITH objects AS (
 SELECT coalesce(relacl,acldefault(CASE WHEN relkind='S' THEN 's' ELSE 'r' END::"char",relowner)) acl
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE nspname=ANY($1) AND relkind IN ('r','p','v','m','f','S')
 UNION ALL SELECT nspacl FROM pg_namespace WHERE nspname=ANY($1)
 UNION ALL SELECT a.attacl FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid
 JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE nspname=ANY($1) AND a.attnum>0 AND NOT a.attisdropped
 UNION ALL SELECT coalesce(proacl,acldefault('f',proowner))
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE nspname=ANY($1))
 SELECT count(*) FROM objects,LATERAL aclexplode(acl) x WHERE grantee=0`, slices.Concat(Schemas, []string{"extensions"})).Scan(&publicCount)
	if err != nil || publicCount != 0 {
		return fmt.Errorf("PUBLIC privileges remaining=%d: %w", publicCount, err)
	}

	expected := map[string]GrantSpec{}
	seenSpec := map[string]bool{}
	for _, g := range slices.Concat(Grants, extra) {
		if g.Kind == "TRIGGER" {
			err := runtime.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE NOT t.tgisinternal AND t.tgenabled IN ('O','A') AND t.tgfoid=to_regprocedure($2)
 AND n.nspname||'.'||c.relname||'.'||t.tgname=$1)`, g.Object, g.Rights).Scan(&ok)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("missing, disabled or misbound trigger %s", g.Object)
			}
			continue
		}
		specKey := g.Kind + "\x00" + g.Object
		if seenSpec[specKey] {
			return fmt.Errorf("duplicate grant specification for %s %s", g.Kind, g.Object)
		}
		if _, exists := expected[g.Object]; exists {
			return fmt.Errorf("duplicate grant specification for %s %s", g.Kind, g.Object)
		}
		seenSpec[specKey] = true
		expected[g.Object] = g
	}

	// Materialize catalog rows before checking privileges so a single-connection pool (MaxConns=1) cannot deadlock.
	type catalogObject struct {
		name, kind string
		oid        uint32
	}
	rows, err := runtime.Query(ctx, `
 SELECT DISTINCT n.nspname||'.'||c.relname,c.oid,c.relkind::text
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname=ANY($1) AND c.relkind IN ('r','p','v','m','f','S')
 UNION ALL
 SELECT n.nspname||'.'||p.proname||'('||replace(oidvectortypes(p.proargtypes),', ',',')||')',p.oid,'function'
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=ANY($1)`, Schemas)
	if err != nil {
		return err
	}
	var objects []catalogObject
	for rows.Next() {
		var o catalogObject
		if err = rows.Scan(&o.name, &o.oid, &o.kind); err != nil {
			rows.Close()
			return err
		}
		objects = append(objects, o)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}

	seen := map[string]bool{}
	for _, o := range objects {
		g, known := expected[o.name]
		if !known {
			return fmt.Errorf("unclassified database object %s (%s)", o.name, o.kind)
		}
		seen[o.name] = true
		fn, rights := "has_table_privilege", "SELECT INSERT UPDATE DELETE TRUNCATE REFERENCES TRIGGER MAINTAIN"
		switch o.kind {
		case "S":
			fn, rights = "has_sequence_privilege", "USAGE SELECT UPDATE"
		case "function":
			fn, rights = "has_function_privilege", "EXECUTE"
		}
		for right := range strings.FieldsSeq(rights) {
			want := hasGrantRight(g.Rights, right)
			if err = runtime.QueryRow(ctx, "SELECT "+fn+"($1::oid,$2)", o.oid, right).Scan(&ok); err != nil || ok != want {
				return fmt.Errorf("privilege mismatch on %s %s: got=%t want=%t err=%w", o.name, right, ok, want, err)
			}
			// PostgreSQL only supports column-level checks for SELECT/INSERT/UPDATE/REFERENCES.
			if o.kind != "S" && o.kind != "function" && !want && isColumnPrivilege(right) {
				var colOK bool
				if err = runtime.QueryRow(ctx, "SELECT has_any_column_privilege($1::oid,$2)", o.oid, right).Scan(&colOK); err != nil || colOK {
					return fmt.Errorf("column privilege leak on %s %s: got=%t err=%w", o.name, right, colOK, err)
				}
			}
		}
	}
	for name := range expected {
		if !seen[name] {
			return fmt.Errorf("missing expected database object %s", name)
		}
	}
	return nil
}
