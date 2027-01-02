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
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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

type Upload struct {
	width, height int32
	schoolID      string
	ID            string `json:"id"`
	State         string `json:"state"`
	Uploaded      int64  `json:"uploaded_bytes"`
	Size          int64  `json:"declared_size"`
	Asset         string `json:"asset_id,omitempty"`
	MIME          string `json:"detected_mime,omitempty"`
	Filename      string `json:"filename"`
	SHA           string `json:"sha256,omitempty"`
}
type response struct{ Body Upload }
type createUpload struct {
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Key    string `header:"Idempotency-Key" required:"true"`
	Body   struct {
		Purpose  string `json:"purpose" enum:"resource_file,community_image,profile_avatar,feedback_attachment,teacher_homepage_image,wiki_image"`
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
	app.RegisterProfileAvatarStore(a, e.storeProfileAvatar)
	p := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}
	app.Register(a, huma.Operation{Method: "POST", Path: uploads, OperationID: "createUpload"}, p, func(ctx context.Context, in *createUpload) (*response, error) {
		u, err := e.create(ctx, a, in)
		return &response{u}, app.ResourceError(err)
	})
	for _, method := range []string{"PUT", "PATCH"} {
		opID := "upload" + method
		op := huma.Operation{Method: method, Path: uploads + "/{id}/content", OperationID: opID, MaxBodyBytes: -1, BodyReadTimeout: -1, RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}}}
		app.Register(a, op, p, func(ctx context.Context, in *chunk) (*response, error) {
			if in.Type != "application/octet-stream" {
				return nil, unsupported()
			}
			u, err := e.append(ctx, a, opID, in)
			return &response{u}, app.ResourceError(err)
		})
	}
	p.Guard = app.None
	for _, method := range []string{"GET", "DELETE"} {
		app.Register(a, huma.Operation{Method: method, Path: uploads + "/{id}", OperationID: "upload" + method}, p, func(ctx context.Context, in *app.ResourceID) (*response, error) {
			uid := app.Current(ctx).ID
			if method == "DELETE" {
				var aborted sqlc.AbortMediaUploadRow
				err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
					if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
						return err
					}
					var err error
					aborted, err = sqlc.New(tx).AbortMediaUpload(ctx, sqlc.AbortMediaUploadParams{ID: in.ID, Uid: uid})
					return err
				})
				if err != nil {
					return nil, app.ResourceError(err)
				}
				if aborted.OldState == "open" {
					if err = e.clean(ctx, a.Pool(), aborted.StagingKey); err != nil {
						return nil, err
					}
				}
			}
			var u Upload
			row, err := a.Queries().GetMediaUpload(ctx, sqlc.GetMediaUploadParams{ID: in.ID, Uid: uid})
			u.ID, u.State, u.Uploaded, u.Size = row.ID, row.State, row.UploadedBytes, row.DeclaredSize
			u.Asset, u.MIME, u.Filename, u.SHA = row.AssetID, row.DetectedMime, row.Filename, row.ExpectedSha256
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
	var sid string
	opts := app.ReplayOptions{
		Pool:    a.Pool(),
		Scope:   "media.create:" + uid,
		Key:     in.Key,
		Request: in,
		Authorize: func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
				return err
			}
			if in.School != "" {
				var err error
				sid, err = sqlc.New(tx).UploadSchoolID(ctx, in.School)
				if err != nil {
					return err
				}
			}
			if e.Storage.ProtectionClassFor(b.Purpose) == objectstore.ProtectionRestricted {
				intake, err := sqlc.New(tx).ReadStorageIntake(ctx)
				if err != nil {
					return err
				}
				if !intake.RestrictedIntake {
					return app.Forbidden()
				}
			}
			if prob := a.CheckGuardScope(ctx, "createUpload", in.School); prob != nil {
				return prob
			}
			return nil
		},
	}
	return app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (Upload, error) {
		u := Upload{State: "open", Size: b.Size, Filename: b.Filename, SHA: b.SHA}
		var err error
		u.ID, err = sqlc.New(tx).NewUploadID(ctx)
		if err != nil {
			return u, err
		}
		if b.Reuse && b.SHA != "" {
			var blob string
			row, err := sqlc.New(tx).LockReusableBlob(ctx, sqlc.LockReusableBlobParams{
				Uid:             uid,
				Purpose:         b.Purpose,
				SchoolID:        sid,
				Sha:             b.SHA,
				Size:            b.Size,
				Driver:          e.Storage.Kind(),
				ProtectionClass: e.Storage.ProtectionClassFor(b.Purpose),
			})
			blob, u.MIME = row.ID, row.MimeType
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return u, err
			}
			if err == nil {
				if !allowsUpload(l, u, b.Purpose) {
					return u, unsupported()
				}
				if b.Purpose == "wiki_image" {
					reader, err := e.Storage.OpenBlob(ctx, tx, blob)
					if err != nil {
						return u, err
					}
					defer func() { _ = reader.Close() }()
					if err = validateWikiUpload(reader, &u); err != nil {
						return u, err
					}
				}
				if err = attach(ctx, tx, &u, sqlc.CreateMediaAssetParams{Uid: uid, Purpose: b.Purpose, SchoolID: sid, Blob: blob}); err != nil {
					return u, err
				}
			}
		}
		if u.State == "open" {
			count, err := sqlc.New(tx).CountOpenUploads(ctx, uid)
			if err != nil {
				return u, err
			}
			if count >= 20 {
				return u, app.NewError(429, "rate_limited", "Too many uploads")
			}
		}
		err = sqlc.New(tx).CreateMediaUpload(ctx, sqlc.CreateMediaUploadParams{
			ID:       u.ID,
			Uid:      uid,
			School:   sid,
			Purpose:  b.Purpose,
			Filename: b.Filename,
			Size:     b.Size,
			Sha:      b.SHA,
			State:    u.State,
			Uploaded: u.Uploaded,
			Mime:     u.MIME,
			Asset:    u.Asset,
		})
		return u, err
	})
}

func (e *Extension) storeProfileAvatar(ctx context.Context, a *app.API, userID, filename string, data []byte) (string, error) {
	const purpose = "profile_avatar"
	if strings.TrimSpace(userID) == "" || len(data) == 0 || !attachment.ValidName(filename) {
		return "", app.Invalid()
	}
	limits, err := attachment.Policy(ctx, a, "", purpose)
	if err != nil {
		return "", err
	}
	if !limits.Enabled {
		return "", app.Forbidden()
	}
	u := Upload{Filename: filename, Size: int64(len(data))}
	if u.Size > limits.Max {
		return "", tooLarge()
	}
	dir := e.Storage.Staging()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := objectstore.CreateStagingTemp(dir, "avatar-*")
	if err != nil {
		return "", err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()
	if _, err := f.Write(data); err != nil {
		return "", err
	}
	if err := u.validateFile(f, limits, purpose); err != nil {
		return "", err
	}
	if err := e.complete(ctx, a.Pool(), &u, f, userID, purpose); err != nil {
		return "", app.ResourceError(err)
	}
	return u.Asset, nil
}

func (u *Upload) validateFile(f *os.File, limits attachment.Limits, purpose string) error {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, u.Size)); err != nil {
		return err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if u.SHA != "" && u.SHA != digest {
		return app.Invalid()
	}
	u.SHA = digest
	var err error
	if u.MIME, err = sniff(f, u.Filename); err != nil {
		return err
	}
	if !allowsUpload(limits, *u, purpose) {
		return unsupported()
	}
	if purpose == "wiki_image" {
		return validateWikiUpload(io.NewSectionReader(f, 0, u.Size), u)
	}
	return nil
}

func allowsUpload(l attachment.Limits, u Upload, purpose string) bool {
	if !l.Allows(u.MIME, u.Filename) {
		return false
	}
	switch purpose {
	case "resource_file":
		return true
	case "community_image", "profile_avatar":
		return attachment.RasterImage(u.MIME)
	case "teacher_homepage_image", "wiki_image":
		return u.MIME == "image/jpeg" || u.MIME == "image/png"
	case "feedback_attachment":
		return attachment.RasterImage(u.MIME) || u.MIME == "application/pdf" || u.MIME == "text/plain"
	default:
		return false
	}
}

func attach(ctx context.Context, tx pgx.Tx, u *Upload, asset sqlc.CreateMediaAssetParams) error {
	asset.Filename, asset.Mime = u.Filename, u.MIME
	asset.Width, asset.Height = u.width, u.height
	id, err := sqlc.New(tx).CreateMediaAsset(ctx, asset)
	if err != nil {
		return err
	}
	u.Asset, u.State, u.Uploaded = id, "ready", u.Size
	return nil
}

type timedReader struct{ *chunk }

func (r timedReader) Read(b []byte) (int, error) {
	_ = r.controller.SetReadDeadline(time.Now().Add(30 * time.Second))
	_ = r.controller.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return r.reader.Read(b)
}

// Guard the file rollback with the original offset. A lost database reply
// can mean the chunk already committed and a new writer took over.
func restoreChunk(ctx context.Context, pool *pgxpool.Pool, id string, offset int64, dirty *os.File) (bool, error) {
	var restored bool
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		affected, err := sqlc.New(tx).ResetMediaUpload(ctx, sqlc.ResetMediaUploadParams{Uploaded: offset, ID: id})
		restored = affected != 0
		if err != nil || !restored || dirty == nil {
			return err
		}
		if err = dirty.Truncate(offset); err != nil {
			return err
		}
		return dirty.Sync()
	})
	return restored, err
}

func (e *Extension) append(ctx context.Context, a *app.API, opID string, in *chunk) (u Upload, err error) {
	uid := app.Current(ctx).ID
	pool := a.Pool()
	var purpose, school, key string
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
			return err
		}
		row, err := sqlc.New(tx).ClaimMediaUpload(ctx, sqlc.ClaimMediaUploadParams{ID: in.ID, Uid: uid, Uploaded: in.Offset})
		u.ID, u.Filename, u.Size, u.Uploaded = row.ID, row.Filename, row.DeclaredSize, row.UploadedBytes
		u.schoolID = row.SchoolID
		u.SHA, purpose, key, school = row.ExpectedSha256, row.Purpose, row.StagingKey, row.School
		if err != nil {
			return err
		}
		if prob := a.CheckGuardScope(ctx, opID, school); prob != nil {
			return prob
		}
		return nil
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
			if (!completing || errors.Is(err, errStorageWrite)) && !terminal {
				restored, restoreErr := restoreChunk(cleanup, pool, u.ID, in.Offset, dirty)
				if restoreErr != nil {
					err = errors.Join(err, restoreErr)
					return
				}
				if restored {
					return
				}
				// A lost acknowledgement can also mean the next chunk already owns this file.
				aborted, checkErr := sqlc.New(pool).MediaUploadAborted(cleanup, u.ID)
				if checkErr != nil {
					err = errors.Join(err, checkErr)
					return
				}
				if !aborted {
					return
				}
			} else {
				_ = sqlc.New(pool).AbortCompletingUpload(cleanup, u.ID)
			}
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
			// Recovery must retain the claimed ID when no row is returned.
			_, err := sqlc.New(tx).AdvanceMediaUpload(ctx, sqlc.AdvanceMediaUploadParams{Uploaded: u.Uploaded, ID: u.ID})
			return err
		})
		return u, err
	}
	_ = in.controller.SetWriteDeadline(time.Time{})
	if err = u.validateFile(f, limits, purpose); err != nil {
		return u, err
	}
	completing = true
	err = e.complete(ctx, pool, &u, f, uid, purpose)
	return u, err
}

func validateWikiUpload(reader io.Reader, u *Upload) error {
	info, err := attachment.ValidateStaticImageReader(reader, attachment.WikiStaticImageOptions)
	ext := strings.ToLower(filepath.Ext(u.Filename))
	if err != nil || info.ContentType != u.MIME || info.SizeBytes != u.Size || info.SHA256 != u.SHA ||
		(info.Format == "png" && ext != ".png") || (info.Format == "jpeg" && ext != ".jpg" && ext != ".jpeg") {
		return unsupported()
	}
	u.width, u.height = int32(info.Width), int32(info.Height)
	return nil
}
