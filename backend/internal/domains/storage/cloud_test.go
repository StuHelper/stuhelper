package storage

import (
	"net/url"
	"strings"
	"testing"
)

func TestSignedObjectDownload(t *testing.T) {
	endpoint, err := url.Parse("https://files.example.org")
	if err != nil {
		t.Fatal(err)
	}
	s3 := newS3(func(name string) string {
		return map[string]string{
			"REGION": "us-east-1", "ACCESS_KEY": "example", "SECRET_KEY": "example", "BUCKET": "files",
		}[name]
	})
	for _, driver := range []*bucket{s3, newCOS(endpoint, "example", "example")} {
		t.Run(driver.Kind(), func(t *testing.T) {
			if _, err := driver.SignedDownload(t.Context(), "invalid", "notes.txt"); err != ErrKey {
				t.Fatal(err)
			}
			location, err := driver.SignedDownload(t.Context(), key, "notes.txt")
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(location)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if !strings.HasSuffix(u.Path, key) || q.Get("response-content-disposition") != "attachment; filename=notes.txt" || q.Get("response-cache-control") != "no-store" {
				t.Fatal("missing object or response overrides")
			}
			if q.Get("q-signature") == "" && q.Get("X-Amz-Signature") == "" {
				t.Fatal("missing signature")
			}
		})
	}
}
