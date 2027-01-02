package attachment

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
)

const (
	CommunityImageMax       = 10 << 20
	ProfileAvatarMax        = 5 << 20
	FeedbackAttachmentMax   = 5 << 20
	TeacherHomepagePhotoMax = 2 << 20
)

var rasterTypes = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

var (
	WikiEditMode = app.StringSpec("wiki.edit_mode", true, "review_required", "read_only", "review_required", "trusted_publish")
	PostsEnabled = app.Field("community.posting", "enabled", app.BoolSpec("community.posts_enabled", true, true))
	Enabled      = app.Field("resources.upload", "enabled", app.BoolSpec("resources.upload_enabled", true, true))
	Size         = app.Field("resources.upload", "max_file_size_mb", app.IntSpec("resources.max_file_size_mb", true, 100, 1, 1024))
	Groups       = app.Field("resources.upload", "allowed_file_groups", app.StringListSpec("resources.allowed_file_groups", true, []string{"pdf", "office", "image", "text", "archive"}, "pdf", "office", "image", "text", "archive", "code"))
)

type Limits struct {
	Enabled bool
	Max     int64
	Groups  []string
}

func Policy(ctx context.Context, a *app.API, school, purpose string) (Limits, error) {
	switch purpose {
	case "profile_avatar":
		return Limits{Enabled: true, Max: ProfileAvatarMax, Groups: []string{"image"}}, nil
	case "feedback_attachment":
		return Limits{Enabled: true, Max: FeedbackAttachmentMax, Groups: []string{"image", "pdf", "text"}}, nil
	case "teacher_homepage_image":
		if school == "" {
			return Limits{}, app.Invalid()
		}
		return Limits{Enabled: true, Max: TeacherHomepagePhotoMax, Groups: []string{"image"}}, nil
	case "wiki_image":
		if school == "" {
			return Limits{}, app.Invalid()
		}
		rows, err := a.Store().Snapshot(ctx, school, WikiEditMode)
		if err != nil {
			return Limits{}, err
		}
		mode, _ := app.PolicyValue(rows, WikiEditMode)
		return Limits{Enabled: mode != "read_only", Max: WikiStaticImageOptions.MaxBytes, Groups: []string{"image"}}, nil
	case "community_image":
		if school == "" {
			return Limits{}, app.Invalid()
		}
		rows, err := a.Store().Snapshot(ctx, school, PostsEnabled)
		if err != nil {
			return Limits{}, err
		}
		enabled, _ := app.PolicyValue(rows, PostsEnabled)
		return Limits{enabled, CommunityImageMax, []string{"image"}}, nil
	}
	if school == "" {
		return Limits{}, app.Invalid()
	}
	rows, err := a.Store().Snapshot(ctx, school, Enabled, Size, Groups)
	if err != nil {
		return Limits{}, err
	}
	enabled, _ := app.PolicyValue(rows, Enabled)
	size, _ := app.PolicyValue(rows, Size)
	groups, _ := app.PolicyValue(rows, Groups)
	return Limits{enabled, int64(size) << 20, groups}, nil
}

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)`)

func ValidName(n string) bool {
	return !strings.EqualFold(filepath.Ext(n), ".svg") && len(n) > 0 && len(n) <= 240 && !strings.ContainsAny(n, "/\\:*?\"<>|") && !strings.Contains(n, "..") && !strings.HasSuffix(n, ".") && strings.TrimSpace(n) == n && !reserved.MatchString(n) && strings.IndexFunc(n, unicode.IsControl) < 0
}
func Group(m, name string) string {
	if RasterImage(m) {
		return "image"
	}
	switch m {
	case "application/pdf":
		return "pdf"
	case "text/plain", "text/markdown", "text/csv":
		if slices.Contains([]string{".go", ".java", ".cpp", ".c", ".h", ".py", ".js", ".ts", ".rs"}, strings.ToLower(filepath.Ext(name))) {
			return "code"
		}
		return "text"
	case "application/zip", "application/x-7z-compressed", "application/x-rar-compressed", "application/vnd.rar", "application/gzip", "application/x-tar":
		return "archive"
	case "application/msword", "application/vnd.ms-excel", "application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/vnd.openxmlformats-officedocument.presentationml.presentation", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/vnd.oasis.opendocument.text":
		return "office"
	}
	return ""
}
func RasterImage(m string) bool { return slices.Contains(rasterTypes, m) }
func Safe(m string) bool {
	return RasterImage(m) || m == "application/pdf" || m == "text/plain" || m == "text/markdown"
}
func (l Limits) Allows(m, name string) bool { return slices.Contains(l.Groups, Group(m, name)) }
