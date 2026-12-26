package attachment

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestWikiStaticImage(t *testing.T) {
	var p, j, g bytes.Buffer
	small := image.NewGray(image.Rect(0, 0, 10, 5))
	if err := png.Encode(&p, small); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, small, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&g, small, nil); err != nil {
		t.Fatal(err)
	}
	opts := WikiStaticImageOptions
	for format, data := range map[string][]byte{"png": p.Bytes(), "jpeg": j.Bytes()} {
		info, err := ValidateStaticImageReader(bytes.NewReader(data), opts)
		if err != nil || info.Format != format || info.ContentType != "image/"+format || info.Width != 10 || info.Height != 5 || len(info.SHA256) != 64 || info.SizeBytes != int64(len(data)) {
			t.Fatalf("%+v %v", info, err)
		}
	}
	chunk := []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00")
	binary.BigEndian.PutUint32(chunk[16:], crc32.ChecksumIEEE(chunk[4:16]))
	animated := append(append(bytes.Clone(p.Bytes()[:33]), chunk...), p.Bytes()[33:]...)
	bad := bytes.Clone(animated)
	binary.BigEndian.PutUint32(bad[33:], 0xffffffff)
	for name, data := range map[string][]byte{"animated": animated, "truncated": p.Bytes()[:41], "corrupt": bad, "gif": g.Bytes(), "webp": []byte("RIFF0000WEBPVP8 "), "svg": []byte("<svg/>"), "fake.jpg": []byte("not a jpeg"), "extra": append(bytes.Clone(p.Bytes()), 1)} {
		if _, err := ValidateStaticImage(data, opts); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if _, err := ValidateStaticImageReader(bytes.NewReader(make([]byte, opts.MaxBytes+1)), opts); err == nil {
		t.Fatal("accepted long stream")
	}
	for _, tc := range []struct {
		w, h int
		ok   bool
	}{{8193, 1, false}, {4096, 4097, false}, {8192, 2048, true}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, tc.w, tc.h))); err != nil {
			t.Fatal(err)
		}
		if _, err := ValidateStaticImage(buf.Bytes(), opts); (err == nil) != tc.ok {
			t.Fatalf("%dx%d: %v", tc.w, tc.h, err)
		}
	}
}
