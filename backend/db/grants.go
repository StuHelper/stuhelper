package db

import (
	"embed"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var Migrations embed.FS

var Schemas = []string{"core", "identity", "billing", "guard", "platform"}

type GrantSpec struct{ Kind, Object, Rights string }

const write = "SELECT, INSERT, UPDATE, DELETE"

var Grants = []GrantSpec{
	{"TABLE", "identity.users", "SELECT"},
	{"TABLE", "identity.sessions", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.policies", "SELECT, INSERT, UPDATE"},
	{"TABLE", "platform.audit_logs", "SELECT, INSERT"},
	{"TABLE", "platform.idempotency_replays", write},
	{"TABLE", "platform.river_job", write},
	{"TABLE", "platform.river_leader", write},
	{"TABLE", "platform.river_queue", write},
	{"TABLE", "platform.river_notification", write},
	{"TABLE", "platform.river_migration", "SELECT"},
	{"SEQUENCE", "platform.river_job_id_seq", "USAGE, SELECT"},
	{"SEQUENCE", "platform.river_notification_id_seq", "USAGE, SELECT"},
	{"FUNCTION", "platform.river_job_state_in_bitmask(bit,platform.river_job_state)", "EXECUTE"},
}

// Run as the migration owner. New sensitive relations require explicit classification.
func PrintGrants(role string, extra ...GrantSpec) string {
	var b strings.Builder
	who := pgx.Identifier{role}.Sanitize()
	b.WriteString("ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;\n")
	for _, s := range Schemas {
		fmt.Fprintf(&b, "REVOKE ALL ON SCHEMA %s FROM PUBLIC, %s;\nGRANT USAGE ON SCHEMA %s TO %s;\n", s, who, s, who)
		for _, kind := range []string{"TABLES", "SEQUENCES", "FUNCTIONS"} {
			fmt.Fprintf(&b, "REVOKE ALL ON ALL %s IN SCHEMA %s FROM PUBLIC, %s;\n", kind, s, who)
			fmt.Fprintf(&b, "ALTER DEFAULT PRIVILEGES IN SCHEMA %s REVOKE ALL ON %s FROM PUBLIC, %s;\n", s, kind, who)
		}
	}
	fmt.Fprintf(&b, "ALTER DEFAULT PRIVILEGES IN SCHEMA core GRANT SELECT ON TABLES TO %s;\n", who)
	fmt.Fprintf(&b, "GRANT SELECT ON ALL TABLES IN SCHEMA core TO %s;\n", who)
	for _, g := range slices.Concat(Grants, extra) {
		if g.Kind == "TABLE" && strings.HasPrefix(g.Object, "core.") {
			fmt.Fprintf(&b, "REVOKE ALL ON TABLE %s FROM %s;\n", g.Object, who)
		}
		if g.Rights == "" {
			continue
		}
		fmt.Fprintf(&b, "GRANT %s ON %s %s TO %s;\n", g.Rights, g.Kind, g.Object, who)
	}
	return b.String()
}
