package appcore

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// MediaGCPaused is checked before claiming work, including retries already in River.
func MediaGCPaused(ctx context.Context, job string) bool {
	raw := strings.TrimSpace(os.Getenv("STUHELPER_MEDIA_GC_PAUSED"))
	if raw == "" {
		return false
	}
	paused, err := strconv.ParseBool(raw)
	if err != nil {
		slog.WarnContext(ctx, "Invalid STUHELPER_MEDIA_GC_PAUSED, pausing cleanup", "job", job)
		return true
	}
	if paused {
		slog.InfoContext(ctx, "Media garbage collection paused", "job", job)
	}
	return paused
}
