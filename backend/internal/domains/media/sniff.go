package media

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/gabriel-vasile/mimetype"
)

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
	if (ext == ".md" || ext == ".tex" || ext == ".txt" || attachment.Group("text/plain", name) == "code") && strings.HasPrefix(http.DetectContentType(b), "text/plain") {
		m = "text/plain"
	}
	return m, nil
}
func unsupported() error { return app.NewError(415, "unsupported_media_type", "Unsupported file type") }
func tooLarge() error    { return app.NewError(413, "payload_too_large", "File exceeds upload limit") }
