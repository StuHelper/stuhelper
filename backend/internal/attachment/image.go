package attachment

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"slices"

	"github.com/gabriel-vasile/mimetype"
)

type StaticImageOptions struct {
	MaxBytes          int64
	MaxDimension      int
	MaxPixels         int64
	AllowedFormats    []string
	RejectAnimatedPNG bool
}

var WikiStaticImageOptions = StaticImageOptions{
	MaxBytes: 20 << 20, MaxDimension: 8192, MaxPixels: 1 << 24,
	AllowedFormats: []string{"png", "jpeg"}, RejectAnimatedPNG: true,
}

type ValidatedStaticImage struct {
	ContentType, Format string
	Width, Height       int
	SizeBytes           int64
	SHA256              string
}

var errStaticImage = errors.New("invalid or oversized static image")

func ValidateStaticImageReader(r io.Reader, opts StaticImageOptions) (ValidatedStaticImage, error) {
	if opts.MaxBytes <= 0 || opts.MaxBytes == math.MaxInt64 {
		return ValidatedStaticImage{}, errStaticImage
	}
	data, err := io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
	if err != nil {
		return ValidatedStaticImage{}, err
	}
	return ValidateStaticImage(data, opts)
}

func ValidateStaticImage(data []byte, opts StaticImageOptions) (ValidatedStaticImage, error) {
	info, _, err := DecodeStaticImage(data, opts)
	return info, err
}

// DecodeStaticImage checks allocation limits before decoding any pixel data.
// Offline transformations can reuse the decoded frame.
func DecodeStaticImage(data []byte, opts StaticImageOptions) (ValidatedStaticImage, image.Image, error) {
	var zero ValidatedStaticImage
	if len(data) == 0 || int64(len(data)) > opts.MaxBytes {
		return zero, nil, errStaticImage
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !slices.Contains(opts.AllowedFormats, format) ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > opts.MaxDimension || cfg.Height > opts.MaxDimension ||
		int64(cfg.Width) > opts.MaxPixels/int64(cfg.Height) {
		return zero, nil, errStaticImage
	}
	mime := mimetype.Detect(data).String()
	if mime != "image/"+format || (format == "png" && opts.RejectAnimatedPNG && !staticPNG(data)) {
		return zero, nil, errStaticImage
	}
	frame, decoded, err := image.Decode(bytes.NewReader(data))
	if err != nil || decoded != format || frame.Bounds().Dx() != cfg.Width || frame.Bounds().Dy() != cfg.Height {
		return zero, nil, errStaticImage
	}
	sum := sha256.Sum256(data)
	return ValidatedStaticImage{mime, format, cfg.Width, cfg.Height, int64(len(data)), hex.EncodeToString(sum[:])}, frame, nil
}

// Check chunk boundaries before slicing. The standard decoder verifies CRCs
// and the image stream but intentionally ignores unknown ancillary chunks.
func staticPNG(data []byte) bool {
	if len(data) < 8 {
		return false
	}
	data = data[8:]
	for len(data) >= 12 {
		n := int64(binary.BigEndian.Uint32(data[:4])) + 12
		if n > int64(len(data)) {
			return false
		}
		switch string(data[4:8]) {
		case "acTL", "fcTL", "fdAT":
			return false
		case "IEND":
			return n == 12 && len(data) == 12
		}
		data = data[n:]
	}
	return false
}
