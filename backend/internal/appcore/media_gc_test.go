package appcore

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestMediaGCPaused(t *testing.T) {
	ctx := t.Context()

	t.Run("unset and false values allow gc", func(t *testing.T) {
		for _, val := range []string{"", "   ", "false", "0", "FALSE"} {
			t.Setenv("STUHELPER_MEDIA_GC_PAUSED", val)
			if MediaGCPaused(ctx, "test_job") {
				t.Fatalf("expected MediaGCPaused(%q)=false", val)
			}
		}
	})

	t.Run("true values pause gc without pii", func(t *testing.T) {
		for _, val := range []string{"true", "1", " TRUE "} {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
			t.Cleanup(func() { slog.SetDefault(prev) })

			t.Setenv("STUHELPER_MEDIA_GC_PAUSED", val)
			if !MediaGCPaused(ctx, "gc_media_blobs") {
				t.Fatalf("expected MediaGCPaused(%q)=true", val)
			}
			line := buf.String()
			if !strings.Contains(line, "level=INFO") || !strings.Contains(line, "job=gc_media_blobs") {
				t.Fatalf("unexpected info log: %s", line)
			}
		}
	})

	t.Run("invalid non-empty value fails closed and warns without echoing raw value", func(t *testing.T) {
		var buf bytes.Buffer
		prev := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
		t.Cleanup(func() { slog.SetDefault(prev) })

		const raw = "secret-invalid-flag"
		t.Setenv("STUHELPER_MEDIA_GC_PAUSED", raw)
		if !MediaGCPaused(ctx, "storage_gc_replicas") {
			t.Fatal("expected invalid non-empty STUHELPER_MEDIA_GC_PAUSED to fail closed")
		}
		line := buf.String()
		if !strings.Contains(line, "level=WARN") || !strings.Contains(line, "job=storage_gc_replicas") {
			t.Fatalf("unexpected warn log: %s", line)
		}
		if strings.Contains(line, raw) {
			t.Fatalf("warning log must not echo raw env value: %s", line)
		}
	})
}
