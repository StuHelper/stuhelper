package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Extension struct {
	Storage objectstore.Store
	hub     blobHub
}

func (*Extension) Capability() string { return "media" }
func (*Extension) RegisterPolicies(r *app.Registry) {
	r.Add(attachment.Enabled)
	r.Add(attachment.Size)
	r.Add(attachment.Groups)
}

type Upload struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Uploaded int64  `json:"uploaded_bytes"`
	Size     int64  `json:"declared_size"`
	Asset    string `json:"asset_id,omitempty"`
	MIME     string `json:"detected_mime,omitempty"`
	Filename string `json:"filename"`
	SHA      string `json:"sha256,omitempty"`
}
type response struct{ Body Upload }
type createUpload struct {
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Key    string `header:"Idempotency-Key" required:"true"`
	Body   struct {
		Purpose  string `json:"purpose" enum:"resource_file,community_image"`
		Filename string `json:"filename"`
		Size     int64  `json:"declared_size" minimum:"1"`
		SHA      string `json:"expected_sha256,omitempty" pattern:"^[0-9a-f]{64}$"`
		Reuse    bool   `json:"reuse_existing,omitempty"`
	}
}
type chunk struct {
	app.ResourceID
	Offset     int64  `header:"Upload-Offset" minimum:"0" required:"true"`
	Type       string `header:"Content-Type"`
	reader     io.Reader
	controller *http.ResponseController
}

func (in *chunk) Resolve(ctx huma.Context) []error {
	_, w := humachi.Unwrap(ctx)
	in.reader = ctx.BodyReader()
	in.controller = http.NewResponseController(w)
	return nil
}

const uploads = "/api/v1/media/uploads"

func (e *Extension) Register(a *app.API) {
	p := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}
	app.Register(a, huma.Operation{Method: "POST", Path: uploads, OperationID: "createUpload"}, p, func(ctx context.Context, in *createUpload) (*response, error) {
		u, err := e.create(ctx, a, in)
		return &response{u}, app.ResourceError(err)
	})
	for _, method := range []string{"PUT", "PATCH"} {
		op := huma.Operation{Method: method, Path: uploads + "/{id}/content", OperationID: "upload" + method, MaxBodyBytes: -1, BodyReadTimeout: -1, RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}}}
		app.Register(a, op, p, func(ctx context.Context, in *chunk) (*response, error) {
			if in.Type != "application/octet-stream" {
				return nil, unsupported()
			}
			u, err := e.append(ctx, a, in)
			return &response{u}, app.ResourceError(err)
		})
	}
	p.Guard = app.None
	for _, method := range []string{"GET", "DELETE"} {
		app.Register(a, huma.Operation{Method: method, Path: uploads + "/{id}", OperationID: "upload" + method}, p, func(ctx context.Context, in *app.ResourceID) (*response, error) {
			uid := app.Current(ctx).ID
			if method == "DELETE" {
				var key string
				err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
					if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
						return err
					}
					return tx.QueryRow(ctx, "UPDATE core.media_uploads SET state='aborted',updated_at=now() WHERE id=$1 AND owner_id=$2 AND state='open' RETURNING staging_key", in.ID, uid).Scan(&key)
				})
				if err != nil {
					return nil, app.ResourceError(err)
				}
				if err = e.clean(ctx, a.Pool(), key); err != nil {
					return nil, err
				}
			}
			var u Upload
			err := a.Pool().QueryRow(ctx, `SELECT id::text,state,uploaded_bytes,declared_size,coalesce(asset_id::text,''),coalesce(detected_mime,''),filename,expected_sha256 FROM core.media_uploads WHERE id=$1 AND owner_id=$2`, in.ID, uid).Scan(&u.ID, &u.State, &u.Uploaded, &u.Size, &u.Asset, &u.MIME, &u.Filename, &u.SHA)
			return &response{u}, app.ResourceError(err)
		})
	}
}
func (e *Extension) create(ctx context.Context, a *app.API, in *createUpload) (Upload, error) {
	b := in.Body
	uid := app.Current(ctx).ID
	if !attachment.ValidName(b.Filename) {
		return Upload{}, app.Invalid()
	}
	l, err := attachment.Policy(ctx, a, in.School, b.Purpose)
	if err != nil {
		return Upload{}, err
	}
	if !l.Enabled {
		return Upload{}, app.Forbidden()
	}
	if b.Size > l.Max {
		return Upload{}, tooLarge()
	}
	opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "media.create:" + uid, Key: in.Key, Request: in}, app.UserActiveOnly)
	return app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (Upload, error) {
		u := Upload{State: "open", Size: b.Size, Filename: b.Filename, SHA: b.SHA}
		var sid string
		if in.School != "" {
			if err := tx.QueryRow(ctx, "SELECT id::text FROM core.schools WHERE slug=$1 AND status='active'", in.School).Scan(&sid); err != nil {
				return u, err
			}
		}
		if err := tx.QueryRow(ctx, "SELECT uuidv7()::text").Scan(&u.ID); err != nil {
			return u, err
		}
		if b.Reuse && b.SHA != "" {
			var blob string
			err := tx.QueryRow(ctx, `SELECT b.id::text,a.mime_type FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.owner_id=$1 AND a.purpose=$2 AND a.state IN ('staging','active') AND b.sha256=$3 AND b.size_bytes=$4 AND b.storage_driver=$5 AND b.state='ready' LIMIT 1 FOR UPDATE OF b`, uid, b.Purpose, b.SHA, b.Size, e.Storage.Kind()).Scan(&blob, &u.MIME)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return u, err
			}
			if err == nil {
				if !allowsUpload(l, u, b.Purpose) {
					return u, unsupported()
				}
				if err = attach(ctx, tx, &u, uid, b.Purpose, blob); err != nil {
					return u, err
				}
			}
		}
		if u.State == "open" {
			var count int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM core.media_uploads WHERE owner_id=$1 AND state IN ('open','completing') AND expires_at>now()", uid).Scan(&count); err != nil {
				return u, err
			}
			if count >= 20 {
				return u, app.NewError(429, "rate_limited", "Too many uploads")
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO core.media_uploads(id,owner_id,school_id,purpose,filename,declared_size,expected_sha256,state,staging_key,uploaded_bytes,detected_mime,asset_id,blob_id)
 VALUES($1::text::uuid,$2,nullif($3,'')::uuid,$4,$5,$6,$7,$8,$1,$9,$10,nullif($11,'')::uuid,(SELECT blob_id FROM core.media_assets WHERE id=nullif($11,'')::uuid))`, u.ID, uid, sid, b.Purpose, b.Filename, b.Size, b.SHA, u.State, u.Uploaded, u.MIME, u.Asset)
		return u, err
	})
}
func allowsUpload(l attachment.Limits, u Upload, purpose string) bool {
	return l.Allows(u.MIME, u.Filename) && (purpose == "resource_file" || attachment.RasterImage(u.MIME))
}

func attach(ctx context.Context, tx pgx.Tx, u *Upload, uid, purpose, blob string) error {
	u.State = "ready"
	u.Uploaded = u.Size
	return tx.QueryRow(ctx, `WITH ref AS (UPDATE core.media_blobs SET ref_count=ref_count+1,state='ready',updated_at=now() WHERE id=$1 AND state IN ('ready','uploading')
 RETURNING *,CASE WHEN old.state='uploading' THEN pg_notify('stuhelper_media_blob',storage_driver||':'||sha256) END)
 INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state) SELECT $2,id,$3,$4,$5,size_bytes,sha256,'staging' FROM ref RETURNING id::text`, blob, uid, purpose, u.Filename, u.MIME).Scan(&u.Asset)
}

type timedReader struct{ *chunk }

func (r timedReader) Read(b []byte) (int, error) {
	_ = r.controller.SetReadDeadline(time.Now().Add(30 * time.Second))
	_ = r.controller.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return r.reader.Read(b)
}

// Guard the file rollback with the original offset. A lost database reply
// can mean the chunk already committed and a new writer took over.
func restoreChunk(ctx context.Context, pool *pgxpool.Pool, id string, offset int64, dirty *os.File) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE core.media_uploads SET state='open',uploaded_bytes=$2,updated_at=now() WHERE id=$1 AND state='completing' AND uploaded_bytes=$2", id, offset)
		if err != nil || tag.RowsAffected() == 0 || dirty == nil {
			return err
		}
		if err = dirty.Truncate(offset); err != nil {
			return err
		}
		return dirty.Sync()
	})
}

func (e *Extension) append(ctx context.Context, a *app.API, in *chunk) (u Upload, err error) {
	uid := app.Current(ctx).ID
	pool := a.Pool()
	var purpose, school, key string
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE core.media_uploads SET state='completing',updated_at=now() WHERE id=$1 AND owner_id=$2 AND state='open' AND uploaded_bytes=$3 AND expires_at>now()
 RETURNING id::text,filename,declared_size,uploaded_bytes,expected_sha256,purpose,staging_key,coalesce((SELECT slug FROM core.schools WHERE id=school_id),'')`, in.ID, uid, in.Offset).Scan(&u.ID, &u.Filename, &u.Size, &u.Uploaded, &u.SHA, &purpose, &key, &school)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return u, app.Conflict()
	}
	if err != nil {
		return u, err
	}
	var f, dirty *os.File
	var completing bool
	defer func() {
		if f != nil {
			defer func() { _ = f.Close() }()
		}
		if err == nil && u.State != "ready" {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err != nil {
			var problem *app.Problem
			terminal := errors.As(err, &problem) && problem.Status < 500
			if !completing && !terminal {
				if restoreErr := restoreChunk(cleanup, pool, u.ID, in.Offset, dirty); restoreErr != nil {
					err = errors.Join(err, restoreErr)
				}
				return
			}
			_, _ = pool.Exec(cleanup, "UPDATE core.media_uploads SET state='aborted',updated_at=now() WHERE id=$1 AND state='completing'", u.ID)
		}
		_ = e.clean(cleanup, pool, key)
	}()
	limits, err := attachment.Policy(ctx, a, school, purpose)
	if err != nil {
		return u, err
	}
	if !limits.Enabled {
		return u, app.Forbidden()
	}
	if u.Size > limits.Max {
		return u, tooLarge()
	}
	if err = os.MkdirAll(e.Storage.Staging(), 0700); err != nil {
		return u, err
	}
	f, err = os.OpenFile(filepath.Join(e.Storage.Staging(), key), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return u, err
	}
	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return u, err
	}
	if offset != u.Uploaded {
		return u, app.Conflict()
	}
	dirty = f
	n, err := io.Copy(f, io.LimitReader(timedReader{in}, u.Size-offset+1))
	if err != nil {
		return u, err
	}
	u.Uploaded += n
	if u.Uploaded > u.Size {
		return u, tooLarge()
	}
	if n == 0 {
		return u, app.Invalid()
	}
	if err = f.Sync(); err != nil {
		return u, err
	}
	if u.Uploaded < u.Size {
		u.State = "open"
		err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
				return err
			}
			return tx.QueryRow(ctx, "UPDATE core.media_uploads SET state='open',uploaded_bytes=$2,updated_at=now() WHERE id=$1 AND state='completing' RETURNING id::text", u.ID, u.Uploaded).Scan(&u.ID)
		})
		return u, err
	}
	_ = in.controller.SetWriteDeadline(time.Time{})
	h := sha256.New()
	if _, err = io.Copy(h, io.NewSectionReader(f, 0, u.Size)); err != nil {
		return u, err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if u.SHA != "" && u.SHA != digest {
		return u, app.Invalid()
	}
	u.SHA = digest
	if u.MIME, err = sniff(f, u.Filename); err != nil {
		return u, err
	}
	if !allowsUpload(limits, u, purpose) {
		return u, unsupported()
	}
	completing = true
	err = e.complete(ctx, pool, &u, f, uid, purpose)
	return u, err
}
