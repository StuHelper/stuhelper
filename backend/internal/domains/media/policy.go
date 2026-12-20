package media

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/gabriel-vasile/mimetype"
)

const CommunityImageMax = 10 << 20

var rasterTypes = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

var (
	PostsEnabled = app.BoolSpec("community.posts_enabled", true, true)
	Enabled      = app.BoolSpec("resources.upload_enabled", true, true)
	Size         = app.IntSpec("resources.max_file_size_mb", true, 100, 1, 1024)
	Groups       = app.StringListSpec("resources.allowed_file_groups", true, []string{"pdf", "office", "image", "text", "archive"}, "pdf", "office", "image", "text", "archive", "code")
)

type Limits struct {
	Enabled bool
	Max     int64
	Groups  []string
}

func Policy(ctx context.Context, a *app.API, school, purpose string) (Limits, error) {
	if purpose == "community_image" {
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
func group(m, name string) string {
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
func (l Limits) Allows(m, name string) bool { return slices.Contains(l.Groups, group(m, name)) }
func sniff(f *os.File, name string) (string, error) {
	b, err := io.ReadAll(io.NewSectionReader(f, 0, 64<<10))
	if err != nil {
		return "", err
	}
	m := strings.Split(mimetype.Detect(b).String(), ";")[0]
	if m == "image/svg+xml" || strings.Contains(strings.ToLower(string(b)), "<svg") {
		return "", unsupported()
	}
	ext := strings.ToLower(filepath.Ext(name))
	if (ext == ".md" || ext == ".tex" || ext == ".txt" || group("text/plain", name) == "code") && strings.HasPrefix(http.DetectContentType(b), "text/plain") {
		m = "text/plain"
	}
	return m, nil
}
func unsupported() error { return app.NewError(415, "unsupported_media_type", "Unsupported file type") }
func tooLarge() error    { return app.NewError(413, "payload_too_large", "File exceeds upload limit") }
