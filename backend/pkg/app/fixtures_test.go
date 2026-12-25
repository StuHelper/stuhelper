package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/legal"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	schoolsPath          = "/api/v1/schools"
	adminSchoolsPath     = "/api/v1/admin/schools"
	catalogRead          = "catalog.read"
	catalogManage        = "catalog.manage"
	moderatePermission   = "reviews.moderate"
	revealPermission     = "reviews.author.read"
	moderationPermission = "moderation.decide"
)

type output[T any] struct{ Body T }

func op(method, path, id string) appcore.Operation {
	return appcore.Operation{Method: method, Path: path, OperationID: id}
}

func TestMain(m *testing.M) { testpg.Run(m) }

var migrated, seeded testpg.Template

func testAPI(t *testing.T, c Config, ext ...Extension) (*API, *pgxpool.Pool) {
	t.Helper()
	if c.Origins == "" {
		c.Origins = localOrigin
	}
	c.CursorKey = rand.Text() + rand.Text()
	template := &migrated
	if c.DevSeed {
		template = &seeded
	}
	// Test-only handlers add no migrations, grants or seed data. Extensions
	// that change the schema have their own migration test.
	f := testdb.Open(t, New(), c, template)
	api, err := New(ext...).Build(f.Config, f.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	return api, f.Owner
}

// Shared HTTP fixtures for community, favorites, and notification tests.
const posts = "schools/east/community/posts"
const square = `{"zone":"square","channel":"campus","title":"Stargazing","body":"Bring a telescope"`
const rev1 = `{"expected_revision":1}`
const defaultConsentsBody = `{"documents":[{"document_key":"terms","version":"v2026-01"},{"document_key":"privacy","version":"v2026-01"}]}`

func publishLegalVersion(t *testing.T, admin client, slug, version string, requireReread bool) string {
	t.Helper()
	translations := make(map[string]legal.LocaleContent, len(legal.SupportedLocales))
	for _, loc := range legal.SupportedLocales {
		translations[loc] = legal.LocaleContent{
			Title:    fmt.Sprintf("%s %s (%s)", slug, version, loc),
			Markdown: fmt.Sprintf("# %s %s\n\nContent for %s.", slug, version, loc),
		}
	}
	createBody, err := json.Marshal(map[string]any{
		"version":        version,
		"require_reread": requireReread,
		"effective_date": "2026-02-01",
		"translations":   translations,
		"reason":         "test publish",
	})
	if err != nil {
		t.Fatal(err)
	}
	admin.do("POST", "admin/legal/documents/"+slug+"/versions", string(createBody), 200)
	preview := decode[legal.LegalPreviewResult](t, admin.do("POST", "admin/legal/documents/"+slug+"/versions/"+version+"/preview", "", 200))
	if !preview.ReadyToPublish || preview.PublicationDigest == "" {
		t.Fatalf("legal preview not ready: %+v", preview)
	}
	pubBody, _ := json.Marshal(map[string]any{
		"expected_revision":  1,
		"publication_digest": preview.PublicationDigest,
		"reason":             "test publish",
	})
	admin.do("POST", "admin/legal/documents/"+slug+"/versions/"+version+"/publish", string(pubBody), 200)
	return preview.PublicationDigest
}

// The template contains database rows and one real local object. Clones
// share the seeded IDs, but neither privileges, rows nor files are shared.
func TestSeededCloneIsolation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := Config{DevSeed: true, Origins: localOrigin}
	first := testdb.Open(t, New(), c, &seeded)
	second := testdb.Open(t, New(), c, &seeded)
	if first.Config.RuntimeRole == second.Config.RuntimeRole || first.Config.StorageRoot == second.Config.StorageRoot {
		t.Fatal("shared clone role or storage")
	}
	read := func(f testdb.Fixture) (string, []byte) {
		t.Helper()
		var key string
		var minimal bool
		if err := f.Runtime.QueryRow(ctx, `SELECT object_key,current_user=$1 AND NOT rolsuper AND NOT has_schema_privilege('core','CREATE')
 FROM core.media_blobs JOIN pg_roles ON rolname=current_user WHERE state='ready' ORDER BY id LIMIT 1`, f.Config.RuntimeRole).Scan(&key, &minimal); err != nil || !minimal {
			t.Fatal("invalid clone login or grants", err)
		}
		name := filepath.Join(f.Config.StorageRoot, key)
		data, err := os.ReadFile(name)
		if err != nil || len(data) == 0 {
			t.Fatal("missing seeded object", err)
		}
		return key, data
	}
	key, data := read(first)
	if err := os.Remove(filepath.Join(first.Config.StorageRoot, key)); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Owner.Exec(ctx, "UPDATE core.media_blobs SET state='deleting' WHERE object_key=$1", key); err != nil {
		t.Fatal(err)
	}
	if k, v := read(second); k != key || !bytes.Equal(data, v) {
		t.Fatal("clones differ or share mutations")
	}
}
