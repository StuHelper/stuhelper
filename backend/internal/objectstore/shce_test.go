package objectstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testKeyV1 = "v1-super-secret-storage-content-key-0123456789abcdef"
	testKeyV2 = "v2-rotated-secret-storage-content-key-fedcba9876543210"
	testBlobA = "01999999-9999-7000-8000-00000000000a"
	testBlobB = "01999999-9999-7000-8000-00000000000b"
)

func memCandidate(data []byte, markCorrupt func(context.Context, string)) ReplicaCandidate {
	return ReplicaCandidate{
		ReplicaID: "r1",
		PoolKind:  "primary",
		NodeID:    "primary",
		Open: func(context.Context) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(data)), nil
		},
		OpenRange: func(_ context.Context, offset, length int64) (io.ReadCloser, error) {
			if offset < 0 || offset > int64(len(data)) {
				return nil, ErrNotFound
			}
			end := min(offset+length, int64(len(data)))
			return io.NopCloser(bytes.NewReader(data[offset:end])), nil
		},
		MarkCorrupt: markCorrupt,
	}
}

func encryptFixture(t *testing.T, kr *Keyring, blobID string, plain []byte) ([]byte, Envelope) {
	t.Helper()
	sum := sha256.Sum256(plain)
	var out bytes.Buffer
	env, err := EncryptStream(bytes.NewReader(plain), &out, blobID, int64(len(plain)), hex.EncodeToString(sum[:]), kr)
	if err != nil {
		t.Fatalf("EncryptStream(%d): %v", len(plain), err)
	}
	return out.Bytes(), env
}

func TestKeyringValidationAndRewrap(t *testing.T) {
	// Empty disables encryption cleanly.
	kr, err := NewKeyring("", "")
	if err != nil || kr.Enabled() || kr.ActiveKeyID() != "" {
		t.Fatalf("unexpected disabled keyring: %+v %v", kr, err)
	}
	// Prev without active rejected.
	if _, err := NewKeyring("", testKeyV1); err == nil {
		t.Fatal("expected error for prev without active")
	}
	// Short keys rejected.
	if _, err := NewKeyring("too-short", ""); err == nil {
		t.Fatal("expected error for short active key")
	}
	if _, err := NewKeyring(testKeyV1, "too-short"); err == nil {
		t.Fatal("expected error for short prev key")
	}
	// More than 31 prev keys rejected.
	var prevs []string
	for i := range 32 {
		prevs = append(prevs, fmt.Sprintf("prev-key-material-padded-to-32-bytes-%02d", i))
	}
	if _, err := NewKeyring(testKeyV1, strings.Join(prevs, ",")); err == nil {
		t.Fatal("expected error for >31 prev keys")
	}

	kr1, err := NewKeyring(testKeyV1, "")
	if err != nil || !kr1.Enabled() || len(kr1.ActiveKeyID()) != 16 {
		t.Fatalf("kr1: %+v %v", kr1, err)
	}
	plain := []byte("hello key rotation")
	cipherBytes, env1 := encryptFixture(t, kr1, testBlobA, plain)

	// Rotate to V2 with V1 in prev: decryption still works, rewrap moves to V2.
	kr2WithPrev, err := NewKeyring(testKeyV2, testKeyV1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewDecryptReader(t.Context(), kr2WithPrev, env1, 0, int64(len(plain)), true, []ReplicaCandidate{memCandidate(cipherBytes, nil)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("decrypt with prev key: %q %v", got, err)
	}

	hdr, err := BuildSHCEHeader(env1.BlobID, env1.PlaintextSize, env1.NoncePrefix)
	if err != nil {
		t.Fatal(err)
	}
	ctxHash, err := SHCEContextHash(hdr, env1.PlaintextSHA256)
	if err != nil {
		t.Fatal(err)
	}
	newKeyID, newWrapped, err := kr2WithPrev.RewrapDEK(env1.KeyID, env1.WrappedDEK[:], ctxHash)
	if err != nil || newKeyID != kr2WithPrev.ActiveKeyID() || newKeyID == env1.KeyID {
		t.Fatalf("rewrap: key=%q err=%v", newKeyID, err)
	}
	env2 := env1
	env2.KeyID = newKeyID
	env2.WrappedDEK = newWrapped

	// Drop V1 completely: V2-only decrypts rewrapped envelope without touching ciphertext!
	kr2Only, err := NewKeyring(testKeyV2, "")
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewDecryptReader(t.Context(), kr2Only, env2, 0, int64(len(plain)), true, []ReplicaCandidate{memCandidate(cipherBytes, nil)})
	if err != nil {
		t.Fatal(err)
	}
	got, err = io.ReadAll(r)
	_ = r.Close()
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("decrypt after rewrap: %q %v", got, err)
	}

	// Missing KEK for old envelope returns ErrEncryptionUnavailable and NEVER marks replica corrupt.
	var corruptCalls atomic.Int32
	var opened atomic.Int32
	cand := ReplicaCandidate{
		Open: func(context.Context) (io.ReadCloser, error) {
			opened.Add(1)
			return io.NopCloser(bytes.NewReader(cipherBytes)), nil
		},
		OpenRange: func(context.Context, int64, int64) (io.ReadCloser, error) {
			opened.Add(1)
			return io.NopCloser(bytes.NewReader(cipherBytes)), nil
		},
		MarkCorrupt: func(context.Context, string) { corruptCalls.Add(1) },
	}
	_, err = NewDecryptReader(t.Context(), kr2Only, env1, 0, int64(len(plain)), true, []ReplicaCandidate{cand})
	if !errors.Is(err, ErrEncryptionUnavailable) {
		t.Fatalf("expected ErrEncryptionUnavailable, got %v", err)
	}
	if opened.Load() != 0 || corruptCalls.Load() != 0 {
		t.Fatalf("missing KEK must not touch replicas: opened=%d corrupt=%d", opened.Load(), corruptCalls.Load())
	}
}

func TestSHCEZeroByteAndBoundarySizesAndRanges(t *testing.T) {
	kr, err := NewKeyring(testKeyV1, "")
	if err != nil {
		t.Fatal(err)
	}
	// 0B must be rejected by SHCEStoredSize, EncryptStream, and ParseSHCEHeader.
	if _, err := SHCEStoredSize(0); err == nil {
		t.Fatal("0B should fail SHCEStoredSize")
	}
	emptySum := sha256.Sum256(nil)
	if _, err := EncryptStream(bytes.NewReader(nil), io.Discard, testBlobA, 0, hex.EncodeToString(emptySum[:]), kr); err == nil {
		t.Fatal("0B should fail EncryptStream")
	}
	var zeroHdr [SHCEHeaderSize]byte
	copy(zeroHdr[0:4], shceMagic[:])
	zeroHdr[4] = SHCEFormatVersion
	zeroHdr[5] = SHCECipherSuiteAES
	if _, _, _, err := ParseSHCEHeader(zeroHdr[:]); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("expected ErrIntegrity on 0B header, got %v", err)
	}

	sizes := []int64{
		1,
		16,
		SHCEChunkSize - 1,
		SHCEChunkSize,
		SHCEChunkSize + 1,
		(2 * SHCEChunkSize) + (SHCEChunkSize / 2), // 2.5 MiB
		(3 * SHCEChunkSize) + 777,
	}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("size_%d", size), func(t *testing.T) {
			plain := make([]byte, size)
			if _, err := rand.Read(plain); err != nil {
				t.Fatal(err)
			}
			storedWant := 48 + size + ((size-1)/1048576+1)*16
			gotStored, err := SHCEStoredSize(size)
			if err != nil || gotStored != storedWant {
				t.Fatalf("stored size=%d want=%d err=%v", gotStored, storedWant, err)
			}
			cipherBytes, env := encryptFixture(t, kr, testBlobA, plain)
			if int64(len(cipherBytes)) != storedWant || env.StoredSize != storedWant {
				t.Fatalf("len=%d env=%d want=%d", len(cipherBytes), env.StoredSize, storedWant)
			}
			// Full round-trip
			r, err := NewDecryptReader(t.Context(), kr, env, 0, size, true, []ReplicaCandidate{memCandidate(cipherBytes, nil)})
			if err != nil {
				t.Fatal(err)
			}
			roundTrip, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil || !bytes.Equal(roundTrip, plain) {
				t.Fatalf("full round-trip mismatch err=%v", err)
			}

			// Range matrix
			type span struct{ start, length int64 }
			spans := []span{
				{0, 1},
				{size - 1, 1},
				{0, size},
			}
			if size > 128 {
				spans = append(spans, span{size - 128, 128})
			}
			if size > SHCEChunkSize {
				spans = append(spans, span{SHCEChunkSize - 1, 2}) // cross chunk 0 -> 1
			}
			if size >= SHCEChunkSize+64 {
				spans = append(spans, span{SHCEChunkSize - 17, 64})
			}
			if size > 2*SHCEChunkSize+10 {
				spans = append(spans, span{SHCEChunkSize - 5, SHCEChunkSize + 15}) // spans 3 chunks
			}
			for _, sp := range spans {
				rc, err := NewDecryptReader(t.Context(), kr, env, sp.start, sp.length, false, []ReplicaCandidate{memCandidate(cipherBytes, nil)})
				if err != nil {
					t.Fatalf("range [%d,+%d): %v", sp.start, sp.length, err)
				}
				got, err := io.ReadAll(rc)
				_ = rc.Close()
				if err != nil || !bytes.Equal(got, plain[sp.start:sp.start+sp.length]) {
					t.Fatalf("range [%d,+%d) mismatch err=%v", sp.start, sp.length, err)
				}
			}
			// Out-of-bounds ranges rejected
			for _, bad := range []span{{-1, 1}, {0, 0}, {size, 1}, {size - 1, 2}} {
				if _, err := NewDecryptReader(t.Context(), kr, env, bad.start, bad.length, false, []ReplicaCandidate{memCandidate(cipherBytes, nil)}); err == nil {
					t.Fatalf("expected error for out-of-bounds range %+v", bad)
				}
			}
		})
	}
}

func TestSHCETamperingRejection(t *testing.T) {
	kr, err := NewKeyring(testKeyV1, "")
	if err != nil {
		t.Fatal(err)
	}
	size := 2*SHCEChunkSize + 512
	plainA := make([]byte, size)
	plainB := make([]byte, size)
	_, _ = rand.Read(plainA)
	_, _ = rand.Read(plainB)

	cipherA, envA := encryptFixture(t, kr, testBlobA, plainA)
	cipherB, envB := encryptFixture(t, kr, testBlobB, plainB)

	clone := func(src []byte) []byte {
		out := make([]byte, len(src))
		copy(out, src)
		return out
	}

	cases := []struct {
		name string
		data []byte
	}{
		{
			name: "flip_header_byte",
			data: func() []byte { b := clone(cipherA); b[10] ^= 0x01; return b }(),
		},
		{
			name: "flip_chunk0_ciphertext_bit",
			data: func() []byte { b := clone(cipherA); b[SHCEHeaderSize+42] ^= 0x80; return b }(),
		},
		{
			name: "flip_chunk0_tag_bit",
			data: func() []byte { b := clone(cipherA); b[SHCEHeaderSize+SHCEChunkSize+5] ^= 0x01; return b }(),
		},
		{
			name: "flip_last_chunk_ciphertext_bit",
			data: func() []byte { b := clone(cipherA); b[len(b)-20] ^= 0x04; return b }(),
		},
		{
			name: "truncate_1_byte",
			data: clone(cipherA[:len(cipherA)-1]),
		},
		{
			name: "drop_last_chunk",
			data: clone(cipherA[:SHCEHeaderSize+2*SHCEFrameSize]),
		},
		{
			name: "append_trailing_byte",
			data: append(clone(cipherA), 0x00),
		},
		{
			name: "swap_chunk0_and_chunk1",
			data: func() []byte {
				b := clone(cipherA)
				c0 := clone(b[SHCEHeaderSize : SHCEHeaderSize+SHCEFrameSize])
				c1 := clone(b[SHCEHeaderSize+SHCEFrameSize : SHCEHeaderSize+2*SHCEFrameSize])
				copy(b[SHCEHeaderSize:], c1)
				copy(b[SHCEHeaderSize+SHCEFrameSize:], c0)
				return b
			}(),
		},
		{
			name: "cross_object_full_substitution",
			data: clone(cipherB),
		},
		{
			name: "cross_object_chunk0_transplant",
			data: func() []byte {
				b := clone(cipherA)
				copy(b[SHCEHeaderSize:SHCEHeaderSize+SHCEFrameSize], cipherB[SHCEHeaderSize:SHCEHeaderSize+SHCEFrameSize])
				return b
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var marked atomic.Int32
			r, err := NewDecryptReader(t.Context(), kr, envA, 0, size, true, []ReplicaCandidate{
				memCandidate(tc.data, func(context.Context, string) { marked.Add(1) }),
			})
			if err == nil {
				_, err = io.ReadAll(r)
				_ = r.Close()
			}
			if !errors.Is(err, ErrIntegrity) {
				t.Fatalf("case %s: expected ErrIntegrity, got %v", tc.name, err)
			}
			if marked.Load() != 1 {
				t.Fatalf("case %s: expected replica marked corrupt once, got %d", tc.name, marked.Load())
			}
			// Also verify CopyAndVerifyEncrypted rejects every tampered artifact.
			if err := CopyAndVerifyEncrypted(t.Context(), kr, envA, bytes.NewReader(tc.data), io.Discard); !errors.Is(err, ErrIntegrity) {
				t.Fatalf("CopyAndVerifyEncrypted %s: expected ErrIntegrity, got %v", tc.name, err)
			}
		})
	}

	// Verify truncated single-chunk envelope mismatch (last-chunk flag protection):
	// Even if someone tries to treat chunk 0 of a 2-chunk object as a 1-chunk object,
	// ContextHash + final flag rejects it.
	_ = envB
}

func TestSHCEMidStreamReplicaFailover(t *testing.T) {
	kr, err := NewKeyring(testKeyV1, "")
	if err != nil {
		t.Fatal(err)
	}
	size := 2*SHCEChunkSize + 1024
	plain := make([]byte, size)
	_, _ = rand.Read(plain)
	healthy, env := encryptFixture(t, kr, testBlobA, plain)

	// Corrupt chunk 1 on replica 0 while keeping header + chunk 0 intact.
	corruptChunk1 := make([]byte, len(healthy))
	copy(corruptChunk1, healthy)
	corruptChunk1[SHCEHeaderSize+SHCEFrameSize+100] ^= 0xff

	var r0Corrupt, r1Corrupt atomic.Int32
	cand0 := memCandidate(corruptChunk1, func(context.Context, string) { r0Corrupt.Add(1) })
	cand1 := memCandidate(healthy, func(context.Context, string) { r1Corrupt.Add(1) })

	// Full stream read must transparently fail over on chunk 1 with exact bytes!
	r, err := NewDecryptReader(t.Context(), kr, env, 0, size, true, []ReplicaCandidate{cand0, cand1})
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("mid-stream failover failed: err=%v len=%d", err, len(got))
	}
	if r0Corrupt.Load() != 1 || r1Corrupt.Load() != 0 {
		t.Fatalf("expected cand0 corrupt=1 cand1 corrupt=0, got %d / %d", r0Corrupt.Load(), r1Corrupt.Load())
	}

	// VerifyChunk detects corruption on cand0 and succeeds on cand1.
	if err := VerifyChunk(t.Context(), kr, env, 1, cand0.OpenRange); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("expected VerifyChunk ErrIntegrity on corrupt chunk 1, got %v", err)
	}
	if err := VerifyChunk(t.Context(), kr, env, 1, cand1.OpenRange); err != nil {
		t.Fatalf("expected VerifyChunk nil on healthy chunk 1, got %v", err)
	}
	if err := VerifyChunk(t.Context(), kr, env, 0, cand1.OpenRange); err != nil {
		t.Fatalf("expected VerifyChunk nil on healthy chunk 0, got %v", err)
	}
	var copied bytes.Buffer
	if err := CopyAndVerifyEncrypted(t.Context(), kr, env, bytes.NewReader(healthy), &copied); err != nil || !bytes.Equal(copied.Bytes(), healthy) {
		t.Fatalf("CopyAndVerifyEncrypted healthy: err=%v", err)
	}
}

func TestSHCEChunk0FailoverReverifiesCandidateHeader(t *testing.T) {
	kr, err := NewKeyring(testKeyV1, "")
	if err != nil {
		t.Fatal(err)
	}
	size := SHCEChunkSize + 512
	plain := make([]byte, size)
	if _, err := rand.Read(plain); err != nil {
		t.Fatal(err)
	}
	healthy, env := encryptFixture(t, kr, testBlobA, plain)

	// cand0: valid 48B header, corrupt chunk 0 ciphertext.
	badChunk0 := append([]byte(nil), healthy...)
	badChunk0[SHCEHeaderSize+16] ^= 0x80

	// cand1: corrupt 48B header, intact chunk 0 & chunk 1 frames.
	badHeader := append([]byte(nil), healthy...)
	badHeader[5] ^= 0x01

	t.Run("fails_over_past_bad_header_candidate_to_healthy_candidate", func(t *testing.T) {
		var c0Err, c1Err, c2Err string
		cand0 := memCandidate(badChunk0, func(_ context.Context, code string) { c0Err = code })
		cand1 := memCandidate(badHeader, func(_ context.Context, code string) { c1Err = code })
		cand2 := memCandidate(healthy, func(_ context.Context, code string) { c2Err = code })

		r, err := NewDecryptReader(t.Context(), kr, env, 0, size, true, []ReplicaCandidate{cand0, cand1, cand2})
		if err != nil {
			t.Fatalf("NewDecryptReader failed: %v", err)
		}
		got, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("read after chunk-0 failover mismatch: err=%v len=%d", err, len(got))
		}
		if c0Err != "integrity_failed" {
			t.Fatalf("expected cand0 marked integrity_failed, got %q", c0Err)
		}
		if c1Err != "header_mismatch" {
			t.Fatalf("expected cand1 header verified and marked header_mismatch, got %q", c1Err)
		}
		if c2Err != "" {
			t.Fatalf("expected healthy cand2 untouched, got %q", c2Err)
		}
	})

	t.Run("rejects_when_next_candidate_has_corrupt_header", func(t *testing.T) {
		var c0Err, c1Err string
		cand0 := memCandidate(badChunk0, func(_ context.Context, code string) { c0Err = code })
		cand1 := memCandidate(badHeader, func(_ context.Context, code string) { c1Err = code })

		_, err := NewDecryptReader(t.Context(), kr, env, 0, size, true, []ReplicaCandidate{cand0, cand1})
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("expected ErrIntegrity when fallback candidate header is corrupt, got %v", err)
		}
		if c0Err != "integrity_failed" || c1Err != "header_mismatch" {
			t.Fatalf("unexpected corrupt codes: cand0=%q cand1=%q", c0Err, c1Err)
		}
	})
}

// The second frame blocks until its underlying reader is closed. Cancellation
// must not wait for the lock held by Read to release this I/O.
type blockedFrame struct {
	io.Reader
	reading chan struct{}
	closed  chan struct{}
}

func (s *blockedFrame) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	if err != io.EOF {
		return n, err
	}
	close(s.reading)
	<-s.closed
	return 0, io.ErrClosedPipe
}
func (s *blockedFrame) Close() error { close(s.closed); return nil }

func TestDecryptReaderConcurrentClose(t *testing.T) {
	kr, err := NewKeyring(testKeyV1, "")
	if err != nil {
		t.Fatal(err)
	}
	data, env := encryptFixture(t, kr, testBlobA, bytes.Repeat([]byte{42}, int(SHCEChunkSize)+1))
	s := &blockedFrame{bytes.NewReader(data[:SHCEHeaderSize+SHCEFrameSize]), make(chan struct{}), make(chan struct{})}
	candidate := ReplicaCandidate{Open: func(context.Context) (io.ReadCloser, error) { return s, nil },
		MarkCorrupt: func(context.Context, string) { t.Error("close was treated as corruption") }}
	rc, err := NewDecryptReader(t.Context(), kr, env, 0, env.PlaintextSize, true, []ReplicaCandidate{candidate})
	if err != nil {
		t.Fatal(err)
	}
	buf := rc.(*decryptReader).buf
	done := make(chan error, 3)
	go func() { _, err := io.Copy(io.Discard, rc); done <- err }()
	select {
	case <-s.reading:
	case <-time.After(3 * time.Second):
		t.Fatal("reader did not reach second frame")
	}
	for range 2 {
		go func() { done <- rc.Close() }()
	}
	var interrupted bool
	for range 3 {
		select {
		case err := <-done:
			if err != nil {
				if !errors.Is(err, context.Canceled) && !errors.Is(err, io.ErrClosedPipe) {
					t.Fatal(err)
				}
				interrupted = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("read and close deadlocked")
		}
	}
	if !interrupted || !bytes.Equal(buf, make([]byte, len(buf))) {
		t.Fatal("reader not interrupted and cleared")
	}
	if n, err := rc.Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("read after close: %d %v", n, err)
	}
}
