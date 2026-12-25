package bhpan_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/StuHelper/stuhelper/backend/pkg/storageadapter/bhpan"
)

func generateTestRSA(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	return priv, pubPEM
}

func TestSessionLoginIdentityQuotaFileAndTransfer(t *testing.T) {
	priv, pubPEM := generateTestRSA(t)
	var mu sync.Mutex
	token := "fixture-one"
	var stored []byte
	var recycled bool
	var host string
	partsUploaded := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/anyshare/oauth2/login":
			http.Redirect(w, r, "/oauth2/signin?login_challenge=ch-1", http.StatusFound)
			return
		case r.Method == http.MethodGet && r.URL.Path == "/oauth2/signin":
			nextData := `{"props":{"pageProps":{"challenge":"ch-1","csrftoken":"csrf-1","device":{"name":"web"},"authconfig":{"vcode_login_config":{"isenable":false,"passwderrcnt":3},"dualfactor_auth_server_status":{"sms":false}}}}}`
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><script id="__NEXT_DATA__">`+nextData+`</script></html>`)
			return
		case r.Method == http.MethodPost && r.URL.Path == "/oauth2/signin":
			var req struct {
				Account  string `json:"account"`
				Password string `json:"password"`
				CSRF     string `json:"_csrf"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			rawEnc, err := base64.StdEncoding.DecodeString(req.Password)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			//nolint:staticcheck // SA1019: mock AnyShare/BHpan /oauth2/signin decrypts protocol-mandated RSA-PKCS1v15 payload.
			plain, err := rsa.DecryptPKCS1v15(rand.Reader, priv, rawEnc)
			if err != nil || req.CSRF != "csrf-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			switch string(plain) {
			case "captcha-pass":
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"code":401001002,"vcode":true}`)
				return
			case "mfa-pass":
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"code":401001031,"mfa":true}`)
				return
			case "good-pass":
				_ = json.NewEncoder(w).Encode(map[string]string{"redirect": "/anyshare/oauth2/login/callback?code=ok"})
				return
			default:
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"code":401001001}`)
				return
			}
		case r.Method == http.MethodGet && r.URL.Path == "/anyshare/oauth2/login/callback":
			http.SetCookie(w, &http.Cookie{Name: "client.oauth2_token", Value: token, Path: "/anyshare/"})
			w.WriteHeader(http.StatusOK)
			return
		case r.Method == http.MethodGet && r.URL.Path == "/anyshare/oauth2/login/refreshToken":
			token = "fixture-two"
			http.SetCookie(w, &http.Cookie{Name: "client.oauth2_token", Value: token, Path: "/anyshare/"})
			w.WriteHeader(http.StatusOK)
			return
		case r.URL.Path == "/data":
			if r.Header.Get("Authorization") != "" && r.Method == http.MethodGet {
				t.Error("bearer leaked to data plane")
			}
			switch r.Method {
			case http.MethodPut:
				b, _ := io.ReadAll(r.Body)
				stored = append(stored, b...)
				w.Header().Set("ETag", `"etag-part"`)
				w.WriteHeader(http.StatusOK)
			case http.MethodPost:
				_, _ = io.WriteString(w, `<CompleteMultipartUploadResult><ETag>ok</ETag></CompleteMultipartUploadResult>`)
			case http.MethodGet:
				span := r.Header.Get("Range")
				if span != "" {
					var s, e int
					_, _ = fmt.Sscanf(span, "bytes=%d-%d", &s, &e)
					w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", s, e, len(stored)))
					w.WriteHeader(http.StatusPartialContent)
					_, _ = w.Write(stored[s : e+1])
					return
				}
				_, _ = w.Write(stored)
			}
			return
		}

		// Control plane endpoints require exact active bearer token.
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/efast/v1/owned-doc-lib":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"type": "department_doc_lib", "id": "gns://dept", "name": "Dept", "rev": "1"},
				{"type": "user_doc_lib", "id": "gns://personal", "name": "Personal", "rev": "1"},
			})
		case "/api/eacp/v1/user/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "user", "userid": "uid-42"})
		case "/api/efast/v1/quota/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"allocated": int64(10 << 30), "used": int64(2 << 30)})
		case "/api/efast/v1/dir/create":
			_ = json.NewEncoder(w).Encode(map[string]any{"docid": "gns://personal/custody"})
		case "/api/efast/v1/dir/list":
			files := []map[string]any{}
			if stored != nil && !recycled {
				files = append(files, map[string]any{"docid": "gns://personal/custody/f1", "name": "blob.enc", "size": int64(len(stored))})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"dirs": []any{}, "files": files})
		case "/api/efast/v2/items/obj123/all":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"object_id": "obj123",
				"doc_id":    "gns://personal/custody/f1",
				"name":      "blob.enc",
				"rev":       "rev-1",
				"size":      int64(len(stored)),
				"type":      "file",
				"doc_lib":   map[string]string{"id": "gns://personal"},
			})
		case "/api/efast/v1/file/osbeginupload":
			stored = nil
			_ = json.NewEncoder(w).Encode(map[string]any{
				"docid": "gns://personal/custody/f1", "rev": "rev-1",
				"authrequest": []string{"PUT", host + "/data", "Content-Type: application/octet-stream"},
			})
		case "/api/efast/v1/file/osinitmultiupload":
			stored = nil
			_ = json.NewEncoder(w).Encode(map[string]any{
				"docid": "gns://personal/custody/f2", "rev": "rev-2", "uploadid": "up-1",
			})
		case "/api/efast/v1/file/osuploadpart":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			idx, _, _ := strings.Cut(req["parts"].(string), "-")
			partsUploaded++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"authrequests": map[string][]string{idx: {"PUT", host + "/data"}},
			})
		case "/api/efast/v1/file/oscompleteupload":
			mw := multipart.NewWriter(w)
			w.Header().Set("Content-Type", mw.FormDataContentType())
			_ = mw.WriteField("xml", "<CompleteMultipartUpload/>")
			_ = mw.WriteField("grant", fmt.Sprintf(`{"authrequest":["POST","%s/data"]}`, host))
			_ = mw.Close()
		case "/api/efast/v1/file/osendupload":
			w.WriteHeader(http.StatusNoContent)
		case "/api/efast/v1/file/osdownload":
			_ = json.NewEncoder(w).Encode(map[string]any{"authrequest": []string{"GET", host + "/data"}})
		case "/api/efast/v1/file/delete":
			recycled = true
			w.WriteHeader(http.StatusNoContent)
		case "/api/efast/v1/recycle/list":
			files := []map[string]any{}
			if recycled {
				files = append(files, map[string]any{"docid": "gns://recycle/f1", "name": "blob.enc", "size": int64(len(stored))})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"dirs": []any{}, "files": files})
		case "/api/efast/v1/recycle/delete":
			recycled = false
			stored = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	host = srv.URL

	client, err := bhpan.NewSessionClient(bhpan.Config{
		CloudURL:             host,
		LocalPublicKeyPEM:    pubPEM,
		AllowLoopbackForTest: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	// Challenge and credential failures
	if err := client.LoginLocal(ctx, "alice", "wrong-pass"); !errors.Is(err, bhpan.ErrCredentials) {
		t.Fatalf("expected ErrCredentials, got %v", err)
	}
	if err := client.LoginLocal(ctx, "alice", "captcha-pass"); !errors.Is(err, bhpan.ErrCaptcha) || !errors.Is(err, bhpan.ErrChallenge) || bhpan.ChallengeOf(err) != bhpan.ChallengeCaptcha {
		t.Fatalf("expected ErrCaptcha, got %v", err)
	}
	if err := client.LoginLocal(ctx, "alice", "mfa-pass"); !errors.Is(err, bhpan.ErrMFA) || !errors.Is(err, bhpan.ErrChallenge) || bhpan.ChallengeOf(err) != bhpan.ChallengeMFA {
		t.Fatalf("expected ErrMFA, got %v", err)
	}

	// Successful login + refresh
	if err := client.LoginLocal(ctx, "alice", "good-pass"); err != nil {
		t.Fatal(err)
	}
	if err := client.RefreshSession(ctx); err != nil {
		t.Fatal(err)
	}

	id, err := client.Identity(ctx)
	if err != nil || id.ID != "uid-42" {
		t.Fatalf("identity: %+v %v", id, err)
	}
	lib, err := client.PersonalLibrary(ctx)
	if err != nil || lib.ID != "gns://personal" {
		t.Fatalf("personal library: %+v %v", lib, err)
	}
	q, err := client.Quota(ctx)
	if err != nil || q.Allocated != 10<<30 || q.Used != 2<<30 || q.Available() != 8<<30 {
		t.Fatalf("quota: %+v %v", q, err)
	}
	dirID, err := client.CreateDirectory(ctx, lib.ID, "stuhelper-custody-01")
	if err != nil || dirID != "gns://personal/custody" {
		t.Fatalf("mkdir: %q %v", dirID, err)
	}

	// Single upload + FileInfo + OpenRange + Open + Delete + RecycleBin + Purge
	payload := []byte("0123456789abcdef")
	up, err := client.Put(ctx, dirID, "blob.enc", bytes.NewReader(payload), int64(len(payload)))
	if err != nil || up.DocumentID != "gns://personal/custody/f1" {
		t.Fatalf("put: %+v %v", up, err)
	}
	meta, err := client.FileInfo(ctx, "obj123")
	if err != nil || meta.Size != int64(len(payload)) || meta.LibraryID != "gns://personal" {
		t.Fatalf("file info: %+v %v", meta, err)
	}
	rc, err := client.OpenRange(ctx, up.DocumentID, 4, 6)
	if err != nil {
		t.Fatal(err)
	}
	part, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || string(part) != "456789" {
		t.Fatalf("range: %q %v", string(part), err)
	}
	rc, err = client.Open(ctx, up.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	full, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(full, payload) {
		t.Fatalf("open: %q %v", string(full), err)
	}
	if err := client.Delete(ctx, up.DocumentID); err != nil {
		t.Fatal(err)
	}
	bin, err := client.RecycleBin(ctx, lib.ID, 0, 100)
	if err != nil || len(bin.Files) != 1 || bin.Files[0].ID != "gns://recycle/f1" {
		t.Fatalf("recycle bin: %+v %v", bin, err)
	}
	if err := client.Purge(ctx, bin.Files[0].ID); err != nil {
		t.Fatal(err)
	}

	// Multipart upload (> 16 MiB)
	big := bytes.Repeat([]byte("xy"), (17<<20)/2)
	if _, err := client.Put(ctx, dirID, "big.enc", bytes.NewReader(big), int64(len(big))); err != nil {
		t.Fatal(err)
	}
	if partsUploaded < 3 {
		t.Fatalf("expected >= 3 multipart chunks, got %d", partsUploaded)
	}

	// Close clears session
	client.Close()
	if _, err := client.Identity(ctx); !errors.Is(err, bhpan.ErrSession) {
		t.Fatalf("expected ErrSession after Close, got %v", err)
	}
}

func TestSSRFAndTrustBoundary(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/api/efast/v1/file/osdownload" {
			_ = json.NewEncoder(w).Encode(map[string]any{"authrequest": []string{"GET", "https://evil.invalid/steal"}})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Production default (AllowLoopbackForTest=false) blocks loopback connections via ssrf.
	prodClient, err := bhpan.NewBearerClient(bhpan.Config{
		CloudURL:    srv.URL,
		BearerToken: "secret-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prodClient.Identity(context.Background()); !errors.Is(err, bhpan.ErrDestination) {
		t.Fatalf("expected SSRF ErrDestination on loopback, got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatal("SSRF blocked request should not reach loopback server")
	}

	// Untrusted data origin in osdownload grant is rejected without making a data request.
	testClient, err := bhpan.NewBearerClient(bhpan.Config{
		CloudURL:             srv.URL,
		BearerToken:          "secret-token",
		Transport:            srv.Client().Transport,
		AllowLoopbackForTest: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testClient.Open(context.Background(), "doc-1"); !errors.Is(err, bhpan.ErrDestination) {
		t.Fatalf("expected ErrDestination for untrusted data origin, got %v", err)
	}
}
