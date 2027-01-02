package appcore

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"

	_ "golang.org/x/image/webp"
)

// SanitizedBody re-encodes a bounded first frame. Callers may pre-clean at
// scrape time. A private content stamp prevents a second lossy JPEG encode
// and cannot be reused after the exported byte slice has changed.
func (v *TeacherHomepageScrapedImage) SanitizedBody() (*TeacherHomepageScrapedImage, error) {
	const limit = 20 << 20
	invalid := errors.New("invalid teacher homepage body image")
	if v == nil || len(v.Data) == 0 || len(v.Data) > limit {
		return nil, invalid
	}
	if v.bodyStamp == sha256.Sum256(v.Data) {
		return v, nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(v.Data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16_777_216 {
		return nil, invalid
	}
	switch format {
	case "jpeg", "png", "gif", "webp":
	default:
		return nil, invalid
	}
	pixels, decoded, err := image.Decode(bytes.NewReader(v.Data))
	if err != nil || decoded != format || pixels.Bounds().Dx() != cfg.Width || pixels.Bounds().Dy() != cfg.Height {
		return nil, invalid
	}
	var buf bytes.Buffer
	mime := "image/jpeg"
	if format == "png" {
		err = png.Encode(&buf, pixels)
		mime = "image/png"
	} else {
		err = jpeg.Encode(&buf, pixels, &jpeg.Options{Quality: 86})
	}
	if err != nil || buf.Len() > limit {
		return nil, invalid
	}
	return &TeacherHomepageScrapedImage{Data: buf.Bytes(), Filename: v.Filename, ContentType: mime, Width: cfg.Width, Height: cfg.Height, bodyStamp: sha256.Sum256(buf.Bytes())}, nil
}
