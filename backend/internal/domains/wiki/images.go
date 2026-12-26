package wiki

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"golang.org/x/image/draw"
)

type sourceImage struct {
	attachment.ValidatedStaticImage
	name, original string
	data           []byte
	derivative     *app.WikiImageDerivative
}

func prepareImage(file app.WikiImportImage, resize bool) (*sourceImage, error) {
	opts := attachment.WikiStaticImageOptions
	input := opts
	if resize {
		// The larger decode budget is confined to the opt-in offline path.
		input.MaxDimension = 16384
		input.MaxPixels = 96 << 20
	}
	info, frame, err := attachment.DecodeStaticImage(file.Data, input)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(path.Ext(file.Filename))
	if !attachment.ValidName(file.Filename) || (info.Format == "png" && ext != ".png") || (info.Format == "jpeg" && ext != ".jpg" && ext != ".jpeg") {
		return nil, errors.New("invalid wiki image filename or extension")
	}
	img := &sourceImage{ValidatedStaticImage: info, data: file.Data, original: info.SHA256, name: file.Filename}
	pixels := int64(info.Width) * int64(info.Height)
	if pixels <= opts.MaxPixels && max(info.Width, info.Height) <= opts.MaxDimension {
		return img, nil
	}
	scale := min(float64(opts.MaxDimension)/float64(max(info.Width, info.Height)), math.Sqrt(float64(opts.MaxPixels)/float64(pixels)))
	w, h := max(1, int(float64(info.Width)*scale)), max(1, int(float64(info.Height)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Avoid a floating-point intermediate proportional to the panorama height.
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), frame, frame.Bounds(), draw.Src, nil)
	var b bytes.Buffer
	if info.Format == "png" {
		err = png.Encode(&b, dst)
	} else {
		err = jpeg.Encode(&b, dst, &jpeg.Options{Quality: 94})
	}
	if err != nil {
		return nil, err
	}
	img.data = b.Bytes()
	img.ValidatedStaticImage, err = attachment.ValidateStaticImage(img.data, opts)
	if err != nil {
		return nil, err
	}
	img.derivative = &app.WikiImageDerivative{OriginalSHA256: info.SHA256, DerivedSHA256: img.SHA256, OriginalWidth: info.Width, OriginalHeight: info.Height, Width: w, Height: h}
	return img, nil
}

type blobWriter struct {
	objectstore.Store
	created []string
}

func (w *blobWriter) put(ctx context.Context, tx pgx.Tx, img *sourceImage) (string, error) {
	driver, class := w.Kind(), w.ProtectionClassFor("wiki_image")
	q := sqlc.New(tx)
	existing, err := q.LockMediaBlob(ctx, sqlc.LockMediaBlobParams{Driver: driver, ProtectionClass: class, Sha: img.SHA256})
	if err == nil {
		if existing.State != "ready" {
			return "", app.Conflict()
		}
		return existing.ID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	size := img.SizeBytes
	if class == objectstore.ProtectionRestricted {
		size, err = objectstore.SHCEStoredSize(size)
		if err != nil {
			return "", err
		}
	}
	b, err := q.CreateMediaBlob(ctx, sqlc.CreateMediaBlobParams{Driver: driver, ProtectionClass: class, Sha: img.SHA256, Size: img.SizeBytes, StoredSize: size, Mime: img.ContentType})
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(w.Staging(), 0700); err != nil {
		return "", err
	}
	src, err := os.CreateTemp(w.Staging(), "wiki-*")
	if err != nil {
		return "", err
	}
	defer removeTemp(src)
	if _, err = src.Write(img.data); err != nil {
		return "", err
	}
	if _, err = src.Seek(0, 0); err != nil {
		return "", err
	}
	if class == objectstore.ProtectionRestricted {
		dst, err := os.CreateTemp(w.Staging(), "wiki-enc-*")
		if err != nil {
			return "", err
		}
		defer removeTemp(dst)
		env, err := w.EncryptBlobToFile(src, dst, b.ID, img.SizeBytes, img.SHA256)
		if err != nil {
			return "", err
		}
		if err = q.InsertStorageEnvelope(ctx, sqlc.InsertStorageEnvelopeParams{BlobID: b.ID, FormatVersion: env.FormatVersion, CipherSuite: env.CipherSuite,
			ChunkSize: env.ChunkSize, KeyID: env.KeyID, NoncePrefix: env.NoncePrefix[:], WrappedDek: env.WrappedDEK[:], HeaderSha256: env.HeaderSHA256}); err != nil {
			return "", err
		}
		if _, err = q.UpsertPrimaryStorageReplica(ctx, b.ID); err != nil {
			return "", err
		}
		if _, err = dst.Seek(0, 0); err != nil {
			return "", err
		}
		src = dst
	}
	w.created = append(w.created, b.ObjectKey)
	if err = w.Put(ctx, b.ObjectKey, src); err != nil {
		return "", err
	}
	return b.ID, nil
}
func removeTemp(f *os.File) { _ = f.Close(); _ = os.Remove(f.Name()) }
