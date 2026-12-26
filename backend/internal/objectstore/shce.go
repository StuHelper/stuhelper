package objectstore

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

const (
	ProtectionStandard   = "standard"
	ProtectionRestricted = "restricted"

	SHCEFormatVersion    uint8  = 1
	SHCECipherSuiteAES   uint8  = 1
	SHCEFlagsV1          uint16 = 0
	SHCEHeaderSize       int64  = 48
	SHCEChunkSize        int64  = 1 << 20 // 1 MiB
	SHCEGCMTagSize       int64  = 16
	SHCEFrameSize        int64  = SHCEChunkSize + SHCEGCMTagSize // 1,048,592 bytes
	SHCEWrappedDEKSize          = 60                             // 12B nonce + 32B encDEK + 16B tag
	SHCEMaxPlaintextSize int64  = 1 << 40                        // 1 TiB
	SHCEMaxPrevKeys             = 31
)

var (
	shceMagic        = [4]byte{'S', 'H', 'C', 'E'}
	shceKEKDomain    = []byte("stuhelper.storage.kek.v1\x00")
	shceKIDDomain    = []byte("stuhelper.storage.kid.v1\x00")
	shceChunkDomain  = []byte("stuhelper.storage.chunk.v1\x00")
	shceWrapDomain   = []byte("SHCE-WRAP-V1")
	errInvalidSHCEIn = errors.New("invalid SHCE v1 parameters")
)

// Envelope holds the immutable header fields and rotatable KEK-wrapped DEK
// stored in core.storage_envelopes for a restricted blob.
type Envelope struct {
	BlobID          string
	FormatVersion   int16
	CipherSuite     int16
	ChunkSize       int32
	KeyID           string
	NoncePrefix     [8]byte
	WrappedDEK      [SHCEWrappedDEKSize]byte
	HeaderSHA256    string
	PlaintextSize   int64
	PlaintextSHA256 string
	StoredSize      int64
}

type kekEntry struct {
	keyID    string
	keyIDRaw [8]byte
	key      [32]byte
}

// Keyring manages one active KEK and up to 31 read-only previous KEKs for
// zero-downtime key rotation.
type Keyring struct {
	active *kekEntry
	byID   map[string]*kekEntry
}

// NewKeyring builds a validated KEK keyring from STUHELPER_STORAGE_CONTENT_KEY
// and STUHELPER_STORAGE_CONTENT_KEYS_PREV. When both are empty, encryption is
// disabled and Enabled() returns false.
func NewKeyring(activeRaw, prevCSV string) (*Keyring, error) {
	activeRaw = strings.TrimSpace(activeRaw)
	prevCSV = strings.TrimSpace(prevCSV)
	if activeRaw == "" && prevCSV == "" {
		return &Keyring{}, nil
	}
	if activeRaw == "" {
		return nil, errors.New("STUHELPER_STORAGE_CONTENT_KEYS_PREV requires STUHELPER_STORAGE_CONTENT_KEY")
	}
	active, err := deriveKEK(activeRaw)
	if err != nil {
		return nil, fmt.Errorf("STUHELPER_STORAGE_CONTENT_KEY: %w", err)
	}
	kr := &Keyring{
		active: active,
		byID:   map[string]*kekEntry{active.keyID: active},
	}
	if prevCSV != "" {
		parts := strings.Split(prevCSV, ",")
		if len(parts) > SHCEMaxPrevKeys {
			return nil, fmt.Errorf("STUHELPER_STORAGE_CONTENT_KEYS_PREV allows at most %d keys", SHCEMaxPrevKeys)
		}
		for _, raw := range parts {
			entry, err := deriveKEK(strings.TrimSpace(raw))
			if err != nil {
				return nil, fmt.Errorf("STUHELPER_STORAGE_CONTENT_KEYS_PREV: %w", err)
			}
			if _, exists := kr.byID[entry.keyID]; !exists {
				kr.byID[entry.keyID] = entry
			}
		}
	}
	return kr, nil
}

func deriveKEK(raw string) (*kekEntry, error) {
	if len(raw) < 32 {
		return nil, errors.New("key material must be at least 32 bytes")
	}
	h := sha256.New()
	h.Write(shceKEKDomain)
	h.Write([]byte(raw))
	var kek [32]byte
	h.Sum(kek[:0])

	kh := sha256.New()
	kh.Write(shceKIDDomain)
	kh.Write(kek[:])
	var kidFull [32]byte
	kh.Sum(kidFull[:0])

	entry := &kekEntry{key: kek}
	copy(entry.keyIDRaw[:], kidFull[:8])
	entry.keyID = hex.EncodeToString(entry.keyIDRaw[:])
	return entry, nil
}

func (k *Keyring) Enabled() bool { return k != nil && k.active != nil }

func (k *Keyring) ActiveKeyID() string {
	if !k.Enabled() {
		return ""
	}
	return k.active.keyID
}

func (k *Keyring) HasKey(keyID string) bool {
	if k == nil {
		return false
	}
	_, ok := k.byID[keyID]
	return ok
}

func buildWrapAAD(keyIDRaw [8]byte, contextHash [32]byte) [52]byte {
	var aad [52]byte
	copy(aad[0:12], shceWrapDomain)
	copy(aad[12:20], keyIDRaw[:])
	copy(aad[20:52], contextHash[:])
	return aad
}

// WrapDEK wraps a 32-byte DEK with the active KEK using AES-256-GCM with random nonce.
func (k *Keyring) WrapDEK(dek [32]byte, contextHash [32]byte) (string, [SHCEWrappedDEKSize]byte, error) {
	var out [SHCEWrappedDEKSize]byte
	if !k.Enabled() {
		return "", out, ErrEncryptionUnavailable
	}
	block, err := aes.NewCipher(k.active.key[:])
	if err != nil {
		return "", out, ErrEncryptionUnavailable
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return "", out, ErrEncryptionUnavailable
	}
	aad := buildWrapAAD(k.active.keyIDRaw, contextHash)
	sealed := aead.Seal(nil, nil, dek[:], aad[:])
	if len(sealed) != SHCEWrappedDEKSize {
		return "", out, ErrEncryptionUnavailable
	}
	copy(out[:], sealed)
	return k.active.keyID, out, nil
}

// UnwrapDEK unwraps a 60-byte wrapped DEK using the KEK identified by keyID.
// Missing KEKs or unwrap failures always return ErrEncryptionUnavailable.
func (k *Keyring) UnwrapDEK(keyID string, wrapped []byte, contextHash [32]byte) ([32]byte, error) {
	var dek [32]byte
	if k == nil || len(wrapped) != SHCEWrappedDEKSize {
		return dek, ErrEncryptionUnavailable
	}
	entry, ok := k.byID[keyID]
	if !ok {
		return dek, ErrEncryptionUnavailable
	}
	block, err := aes.NewCipher(entry.key[:])
	if err != nil {
		return dek, ErrEncryptionUnavailable
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return dek, ErrEncryptionUnavailable
	}
	aad := buildWrapAAD(entry.keyIDRaw, contextHash)
	plain, err := aead.Open(nil, nil, wrapped, aad[:])
	if err != nil || len(plain) != len(dek) {
		clear(plain)
		return dek, ErrEncryptionUnavailable
	}
	copy(dek[:], plain)
	clear(plain)
	return dek, nil
}

// RewrapDEK unwraps a DEK from oldKeyID and re-wraps it under the active KEK.
func (k *Keyring) RewrapDEK(oldKeyID string, oldWrapped []byte, contextHash [32]byte) (string, [SHCEWrappedDEKSize]byte, error) {
	var zero [SHCEWrappedDEKSize]byte
	if !k.Enabled() {
		return "", zero, ErrEncryptionUnavailable
	}
	dek, err := k.UnwrapDEK(oldKeyID, oldWrapped, contextHash)
	if err != nil {
		return "", zero, err
	}
	defer clear(dek[:])
	return k.WrapDEK(dek, contextHash)
}

// SHCEStoredSize returns the exact physical ciphertext size S_stored(L) for
// plaintext length L (1 <= L <= 1 TiB).
func SHCEStoredSize(plaintextSize int64) (int64, error) {
	if plaintextSize < 1 || plaintextSize > SHCEMaxPlaintextSize {
		return 0, fmt.Errorf("%w: plaintext size %d out of bounds", errInvalidSHCEIn, plaintextSize)
	}
	chunks := (plaintextSize-1)/SHCEChunkSize + 1
	return SHCEHeaderSize + plaintextSize + chunks*SHCEGCMTagSize, nil
}

// SHCEChunkCount returns the number of 1 MiB chunks for plaintext length L.
func SHCEChunkCount(plaintextSize int64) (uint32, error) {
	if plaintextSize < 1 || plaintextSize > SHCEMaxPlaintextSize {
		return 0, fmt.Errorf("%w: plaintext size %d out of bounds", errInvalidSHCEIn, plaintextSize)
	}
	return uint32((plaintextSize-1)/SHCEChunkSize + 1), nil
}

func parseUUIDBytes(id string) ([16]byte, error) {
	var out [16]byte
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return out, fmt.Errorf("%w: invalid uuid", errInvalidSHCEIn)
	}
	clean := id[0:8] + id[9:13] + id[14:18] + id[19:23] + id[24:36]
	n, err := hex.Decode(out[:], []byte(clean))
	if err != nil || n != 16 {
		return out, fmt.Errorf("%w: invalid uuid hex", errInvalidSHCEIn)
	}
	return out, nil
}

func parseSHA256Bytes(s string) ([32]byte, error) {
	var out [32]byte
	if len(s) != 64 || strings.ToLower(s) != s {
		return out, fmt.Errorf("%w: invalid sha256", errInvalidSHCEIn)
	}
	n, err := hex.Decode(out[:], []byte(s))
	if err != nil || n != 32 {
		return out, fmt.Errorf("%w: invalid sha256 hex", errInvalidSHCEIn)
	}
	return out, nil
}

// BuildSHCEHeader constructs the immutable 48-byte SHCE v1 file header.
func BuildSHCEHeader(blobID string, plaintextSize int64, noncePrefix [8]byte) ([SHCEHeaderSize]byte, error) {
	var hdr [SHCEHeaderSize]byte
	if plaintextSize < 1 || plaintextSize > SHCEMaxPlaintextSize {
		return hdr, fmt.Errorf("%w: invalid plaintext size %d", errInvalidSHCEIn, plaintextSize)
	}
	uuidRaw, err := parseUUIDBytes(blobID)
	if err != nil {
		return hdr, err
	}
	copy(hdr[0:4], shceMagic[:])
	hdr[4] = SHCEFormatVersion
	hdr[5] = SHCECipherSuiteAES
	binary.BigEndian.PutUint16(hdr[6:8], SHCEFlagsV1)
	binary.BigEndian.PutUint32(hdr[8:12], uint32(SHCEChunkSize))
	copy(hdr[12:20], noncePrefix[:])
	binary.BigEndian.PutUint64(hdr[20:28], uint64(plaintextSize))
	copy(hdr[28:44], uuidRaw[:])
	// hdr[44:48] reserved = 0x00000000
	return hdr, nil
}

// ParseSHCEHeader validates a 48-byte SHCE v1 header and extracts its fields.
func ParseSHCEHeader(raw []byte) (blobID [16]byte, plaintextSize int64, noncePrefix [8]byte, err error) {
	if len(raw) != int(SHCEHeaderSize) {
		return blobID, 0, noncePrefix, ErrIntegrity
	}
	if subtle.ConstantTimeCompare(raw[0:4], shceMagic[:]) != 1 ||
		raw[4] != SHCEFormatVersion ||
		raw[5] != SHCECipherSuiteAES ||
		binary.BigEndian.Uint16(raw[6:8]) != SHCEFlagsV1 ||
		binary.BigEndian.Uint32(raw[8:12]) != uint32(SHCEChunkSize) ||
		binary.BigEndian.Uint32(raw[44:48]) != 0 {
		return blobID, 0, noncePrefix, ErrIntegrity
	}
	sz := binary.BigEndian.Uint64(raw[20:28])
	if sz < 1 || sz > uint64(SHCEMaxPlaintextSize) {
		return blobID, 0, noncePrefix, ErrIntegrity
	}
	copy(noncePrefix[:], raw[12:20])
	copy(blobID[:], raw[28:44])
	return blobID, int64(sz), noncePrefix, nil
}

// SHCEHeaderSHA256 computes the lowercase hex SHA-256 of the 48-byte header.
func SHCEHeaderSHA256(hdr [SHCEHeaderSize]byte) string {
	sum := sha256.Sum256(hdr[:])
	return hex.EncodeToString(sum[:])
}

// SHCEContextHash computes the 32-byte context binding digest for WrapAAD and ChunkAAD.
func SHCEContextHash(hdr [SHCEHeaderSize]byte, plaintextSHA256 string) ([32]byte, error) {
	var out [32]byte
	shaRaw, err := parseSHA256Bytes(plaintextSHA256)
	if err != nil {
		return out, err
	}
	h := sha256.New()
	h.Write(shceChunkDomain)
	h.Write(hdr[:])
	h.Write(shaRaw[:])
	h.Sum(out[:0])
	return out, nil
}

func shceChunkNonce(noncePrefix [8]byte, chunkIndex uint32) [12]byte {
	var nonce [12]byte
	copy(nonce[0:8], noncePrefix[:])
	binary.BigEndian.PutUint32(nonce[8:12], chunkIndex)
	return nonce
}

func shceChunkAAD(contextHash [32]byte, chunkIndex uint32, isFinal bool) [37]byte {
	var aad [37]byte
	copy(aad[0:32], contextHash[:])
	binary.BigEndian.PutUint32(aad[32:36], chunkIndex)
	if isFinal {
		aad[36] = 1
	}
	return aad
}

func shceChunkPlainLen(plaintextSize int64, chunkIndex uint32) int64 {
	rem := plaintextSize - int64(chunkIndex)*SHCEChunkSize
	if rem > SHCEChunkSize {
		return SHCEChunkSize
	}
	return rem
}

func shcePhysicalRange(plaintextSize, start, length int64) (firstChunk, lastChunk uint32, physStart, physEnd int64, err error) {
	if plaintextSize < 1 || plaintextSize > SHCEMaxPlaintextSize || start < 0 || length < 1 || start > plaintextSize-length {
		return 0, 0, 0, 0, fmt.Errorf("%w: invalid logical range [%d, +%d) for size %d", errInvalidSHCEIn, start, length, plaintextSize)
	}
	end := start + length - 1
	firstChunk = uint32(start / SHCEChunkSize)
	lastChunk = uint32(end / SHCEChunkSize)
	lastPlainLen := shceChunkPlainLen(plaintextSize, lastChunk)
	physStart = SHCEHeaderSize + int64(firstChunk)*SHCEFrameSize
	physEnd = SHCEHeaderSize + int64(lastChunk)*SHCEFrameSize + (lastPlainLen + SHCEGCMTagSize) - 1
	return firstChunk, lastChunk, physStart, physEnd, nil
}

// EncryptToFile streams plaintext from src into dst using SHCE v1 (48B header +
// 1 MiB AES-256-GCM frames) with constant O(1) memory (~1 MiB buffer).
func EncryptToFile(src *os.File, dst *os.File, blobID string, plaintextSize int64, plaintextSHA256 string, kr *Keyring) (Envelope, error) {
	if src == nil || dst == nil {
		return Envelope{}, errInvalidSHCEIn
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return Envelope{}, err
	}
	if _, err := dst.Seek(0, io.SeekStart); err != nil {
		return Envelope{}, err
	}
	if err := dst.Truncate(0); err != nil {
		return Envelope{}, err
	}
	env, err := EncryptStream(src, dst, blobID, plaintextSize, plaintextSHA256, kr)
	if err != nil {
		return Envelope{}, err
	}
	if err := dst.Sync(); err != nil {
		return Envelope{}, err
	}
	if _, err := dst.Seek(0, io.SeekStart); err != nil {
		return Envelope{}, err
	}
	return env, nil
}

// EncryptStream streams plaintext from src to dst in SHCE v1 format using O(1) memory.
func EncryptStream(src io.Reader, dst io.Writer, blobID string, plaintextSize int64, plaintextSHA256 string, kr *Keyring) (Envelope, error) {
	if !kr.Enabled() {
		return Envelope{}, ErrEncryptionUnavailable
	}
	storedSize, err := SHCEStoredSize(plaintextSize)
	if err != nil {
		return Envelope{}, err
	}
	var noncePrefix [8]byte
	if _, err := rand.Read(noncePrefix[:]); err != nil {
		return Envelope{}, err
	}
	hdr, err := BuildSHCEHeader(blobID, plaintextSize, noncePrefix)
	if err != nil {
		return Envelope{}, err
	}
	ctxHash, err := SHCEContextHash(hdr, plaintextSHA256)
	if err != nil {
		return Envelope{}, err
	}
	var dek [32]byte
	if _, err := rand.Read(dek[:]); err != nil {
		return Envelope{}, err
	}
	defer clear(dek[:])

	keyID, wrappedDEK, err := kr.WrapDEK(dek, ctxHash)
	if err != nil {
		return Envelope{}, err
	}
	block, err := aes.NewCipher(dek[:])
	if err != nil {
		return Envelope{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Envelope{}, err
	}
	if _, err := dst.Write(hdr[:]); err != nil {
		return Envelope{}, err
	}
	buf := make([]byte, SHCEFrameSize)
	defer clear(buf)

	written := SHCEHeaderSize
	remaining := plaintextSize
	var chunkIdx uint32
	for remaining > 0 {
		plainLen := min(remaining, SHCEChunkSize)
		if _, err := io.ReadFull(src, buf[:plainLen]); err != nil {
			return Envelope{}, err
		}
		remaining -= plainLen
		nonce := shceChunkNonce(noncePrefix, chunkIdx)
		aad := shceChunkAAD(ctxHash, chunkIdx, remaining == 0)
		sealed := gcm.Seal(buf[:0], nonce[:], buf[:plainLen], aad[:])
		n, err := dst.Write(sealed)
		if err != nil {
			return Envelope{}, err
		}
		written += int64(n)
		chunkIdx++
	}
	// Reject sources longer than declared plaintextSize.
	var extra [1]byte
	if n, err := src.Read(extra[:]); n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
		if n > 0 {
			return Envelope{}, fmt.Errorf("%w: source exceeded declared plaintext size", errInvalidSHCEIn)
		}
		return Envelope{}, err
	}
	if written != storedSize {
		return Envelope{}, fmt.Errorf("%w: stored size mismatch", errInvalidSHCEIn)
	}
	return Envelope{
		BlobID:          blobID,
		FormatVersion:   int16(SHCEFormatVersion),
		CipherSuite:     int16(SHCECipherSuiteAES),
		ChunkSize:       int32(SHCEChunkSize),
		KeyID:           keyID,
		NoncePrefix:     noncePrefix,
		WrappedDEK:      wrappedDEK,
		HeaderSHA256:    SHCEHeaderSHA256(hdr),
		PlaintextSize:   plaintextSize,
		PlaintextSHA256: plaintextSHA256,
		StoredSize:      storedSize,
	}, nil
}

// ReplicaCandidate supplies range reads and corrupt reporting for one replica
// of a restricted blob.
type ReplicaCandidate struct {
	ReplicaID   string
	PoolKind    string
	NodeID      string
	Open        func(ctx context.Context) (io.ReadCloser, error)
	OpenRange   func(ctx context.Context, offset, length int64) (io.ReadCloser, error)
	MarkCorrupt func(ctx context.Context, errCode string)
}

func prepareDecryptContext(kr *Keyring, env Envelope) (gcm cipher.AEAD, expectedHeader [SHCEHeaderSize]byte, ctxHash [32]byte, numChunks uint32, err error) {
	if env.FormatVersion != int16(SHCEFormatVersion) || env.CipherSuite != int16(SHCECipherSuiteAES) || int64(env.ChunkSize) != SHCEChunkSize {
		return nil, expectedHeader, ctxHash, 0, ErrIntegrity
	}
	numChunks, err = SHCEChunkCount(env.PlaintextSize)
	if err != nil {
		return nil, expectedHeader, ctxHash, 0, ErrIntegrity
	}
	expectedHeader, err = BuildSHCEHeader(env.BlobID, env.PlaintextSize, env.NoncePrefix)
	if err != nil {
		return nil, expectedHeader, ctxHash, 0, ErrIntegrity
	}
	if env.HeaderSHA256 != "" && subtle.ConstantTimeCompare([]byte(SHCEHeaderSHA256(expectedHeader)), []byte(env.HeaderSHA256)) != 1 {
		return nil, expectedHeader, ctxHash, 0, ErrIntegrity
	}
	ctxHash, err = SHCEContextHash(expectedHeader, env.PlaintextSHA256)
	if err != nil {
		return nil, expectedHeader, ctxHash, 0, ErrIntegrity
	}
	// CRITICAL: Unwrap DEK BEFORE touching any remote replica. Missing KEKs
	// always return ErrEncryptionUnavailable and never mark replicas corrupt.
	dek, err := kr.UnwrapDEK(env.KeyID, env.WrappedDEK[:], ctxHash)
	if err != nil {
		return nil, expectedHeader, ctxHash, 0, err
	}
	defer clear(dek[:])

	block, err := aes.NewCipher(dek[:])
	if err != nil {
		return nil, expectedHeader, ctxHash, 0, ErrEncryptionUnavailable
	}
	gcm, err = cipher.NewGCM(block)
	if err != nil {
		return nil, expectedHeader, ctxHash, 0, ErrEncryptionUnavailable
	}
	return gcm, expectedHeader, ctxHash, numChunks, nil
}

type decryptReader struct {
	// Read owns the frame and stream state. Cancel before waiting for mu so
	// a blocked replica open/read cannot prevent Close from making progress.
	mu             sync.Mutex
	cancel         context.CancelFunc
	release        func()
	ctx            context.Context
	gcm            cipher.AEAD
	expectedHeader [SHCEHeaderSize]byte
	ctxHash        [32]byte
	noncePrefix    [8]byte
	plaintextSize  int64
	numChunks      uint32
	firstChunk     uint32
	lastChunk      uint32
	curChunk       uint32
	headSkip       int64
	tailCut        int64
	physEnd        int64
	verifyHeader   bool
	checkTrailing  bool
	headerVerified bool

	candidates []ReplicaCandidate
	candIdx    int
	stream     io.ReadCloser

	buf    []byte
	plain  []byte
	closed bool
}

// NewDecryptReader opens an O(1)-memory streaming AES-256-GCM decryptor for
// logical byte range [start, start+length) with automatic per-chunk failover
// across candidate replicas. DEK unwrapping happens before any replica I/O.
func NewDecryptReader(ctx context.Context, kr *Keyring, env Envelope, start, length int64, verifyHeader bool, candidates []ReplicaCandidate) (io.ReadCloser, error) {
	firstChunk, lastChunk, _, physEnd, err := shcePhysicalRange(env.PlaintextSize, start, length)
	if err != nil {
		return nil, err
	}
	gcm, expectedHeader, ctxHash, numChunks, err := prepareDecryptContext(kr, env)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, ErrNotFound
	}
	ctx, cancel := context.WithCancel(ctx)
	r := &decryptReader{
		cancel:         cancel,
		ctx:            ctx,
		gcm:            gcm,
		expectedHeader: expectedHeader,
		ctxHash:        ctxHash,
		noncePrefix:    env.NoncePrefix,
		plaintextSize:  env.PlaintextSize,
		numChunks:      numChunks,
		firstChunk:     firstChunk,
		lastChunk:      lastChunk,
		curChunk:       firstChunk,
		headSkip:       start % SHCEChunkSize,
		tailCut:        (start+length-1)%SHCEChunkSize + 1,
		physEnd:        physEnd,
		verifyHeader:   verifyHeader,
		checkTrailing:  verifyHeader && start == 0 && length == env.PlaintextSize,
		candidates:     candidates,
		buf:            make([]byte, SHCEFrameSize),
	}
	// Eagerly authenticate the first chunk (and header when verifyHeader) so
	// unrecoverable header/first-chunk corruption fails before HTTP headers go out.
	if err := r.loadNextChunk(); err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

func (r *decryptReader) closeStream() {
	if r.stream != nil {
		r.release()
		r.release = nil
		r.stream = nil
	}
	r.headerVerified = false
}

func (r *decryptReader) markAndAdvance(errCode string, markCorrupt bool) {
	r.closeStream()
	if markCorrupt && r.candIdx < len(r.candidates) && r.ctx.Err() == nil {
		if fn := r.candidates[r.candIdx].MarkCorrupt; fn != nil {
			fn(r.ctx, errCode)
		}
	}
	r.candIdx++
}

func (r *decryptReader) loadNextChunk() error {
	if r.curChunk > r.lastChunk {
		return io.EOF
	}
	var lastErr error
	for r.candIdx < len(r.candidates) {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		cand := r.candidates[r.candIdx]
		if r.stream == nil {
			needHeader := r.verifyHeader && !r.headerVerified && r.curChunk == 0
			var rc io.ReadCloser
			var err error
			if needHeader {
				if r.checkTrailing && cand.Open != nil {
					rc, err = cand.Open(r.ctx)
				} else {
					rc, err = cand.OpenRange(r.ctx, 0, r.physEnd+1)
				}
			} else {
				physStart := SHCEHeaderSize + int64(r.curChunk)*SHCEFrameSize
				rc, err = cand.OpenRange(r.ctx, physStart, r.physEnd-physStart+1)
			}
			if err != nil {
				if r.ctx.Err() != nil {
					return r.ctx.Err()
				}
				lastErr = err
				r.markAndAdvance("not_found", errors.Is(err, ErrNotFound))
				continue
			}
			r.stream = rc
			// Some sources only unblock Read on Close. The callback captures
			// this stream alone and never touches reader state under mu.
			closeOnce := sync.OnceFunc(func() { _ = rc.Close() })
			stop := context.AfterFunc(r.ctx, closeOnce)
			r.release = func() { stop(); closeOnce() }
			if needHeader {
				var hdr [SHCEHeaderSize]byte
				if _, err := io.ReadFull(r.stream, hdr[:]); err != nil {
					if r.ctx.Err() != nil {
						r.closeStream()
						return r.ctx.Err()
					}
					lastErr = ErrIntegrity
					r.markAndAdvance("header_truncated", true)
					continue
				}
				if subtle.ConstantTimeCompare(hdr[:], r.expectedHeader[:]) != 1 {
					lastErr = ErrIntegrity
					r.markAndAdvance("header_mismatch", true)
					continue
				}
				r.headerVerified = true
			}
		}

		plainLen := shceChunkPlainLen(r.plaintextSize, r.curChunk)
		frameLen := plainLen + SHCEGCMTagSize
		if _, err := io.ReadFull(r.stream, r.buf[:frameLen]); err != nil {
			if r.ctx.Err() != nil {
				r.closeStream()
				return r.ctx.Err()
			}
			truncated := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
			if truncated {
				lastErr = ErrIntegrity
				r.markAndAdvance("truncated", true)
			} else {
				lastErr = err
				r.markAndAdvance("io_failed", false)
			}
			continue
		}

		isFinal := r.curChunk == r.numChunks-1
		nonce := shceChunkNonce(r.noncePrefix, r.curChunk)
		aad := shceChunkAAD(r.ctxHash, r.curChunk, isFinal)
		plain, err := r.gcm.Open(r.buf[:0], nonce[:], r.buf[:frameLen], aad[:])
		if err != nil {
			lastErr = ErrIntegrity
			r.markAndAdvance("integrity_failed", true)
			continue
		}

		// When doing a full-object Open stream, ensure no trailing garbage follows the final chunk.
		if r.checkTrailing && r.curChunk == r.lastChunk && cand.Open != nil {
			var extra [1]byte
			n, probeErr := r.stream.Read(extra[:])
			if n > 0 || (probeErr != nil && !errors.Is(probeErr, io.EOF)) {
				lastErr = ErrIntegrity
				r.markAndAdvance("trailing_bytes", true)
				continue
			}
		}

		lo := int64(0)
		hi := int64(len(plain))
		if r.curChunk == r.firstChunk {
			lo = r.headSkip
		}
		if r.curChunk == r.lastChunk {
			hi = r.tailCut
		}
		r.plain = plain[lo:hi]
		r.curChunk++
		if r.curChunk > r.lastChunk {
			r.closeStream()
		}
		return nil
	}
	if lastErr == nil {
		return ErrIntegrity
	}
	return lastErr
}

func (r *decryptReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return 0, io.ErrClosedPipe
	}
	for len(r.plain) == 0 {
		if err := r.loadNextChunk(); err != nil {
			return 0, err
		}
	}
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n := copy(p, r.plain)
	r.plain = r.plain[n:]
	return n, nil
}

func (r *decryptReader) Close() error {
	r.cancel()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.closeStream()
	clear(r.buf)
	r.plain = nil
	return nil
}

// VerifyChunk authenticates one specific 1 MiB chunk (and the 48-byte header
// when chunkIndex == 0) from a replica using O(1) memory.
func VerifyChunk(ctx context.Context, kr *Keyring, env Envelope, chunkIndex uint32, openRange func(ctx context.Context, offset, length int64) (io.ReadCloser, error)) error {
	gcm, expectedHeader, ctxHash, numChunks, err := prepareDecryptContext(kr, env)
	if err != nil {
		return err
	}
	if chunkIndex >= numChunks {
		return fmt.Errorf("%w: chunk index %d out of range [0,%d)", errInvalidSHCEIn, chunkIndex, numChunks)
	}
	plainLen := shceChunkPlainLen(env.PlaintextSize, chunkIndex)
	frameLen := plainLen + SHCEGCMTagSize
	physStart := SHCEHeaderSize + int64(chunkIndex)*SHCEFrameSize
	reqOffset := physStart
	reqLen := frameLen
	checkHeader := chunkIndex == 0
	if checkHeader {
		reqOffset = 0
		reqLen = SHCEHeaderSize + frameLen
	}
	rc, err := openRange(ctx, reqOffset, reqLen)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	if checkHeader {
		var hdr [SHCEHeaderSize]byte
		if _, err := io.ReadFull(rc, hdr[:]); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrIntegrity
		}
		if subtle.ConstantTimeCompare(hdr[:], expectedHeader[:]) != 1 {
			return ErrIntegrity
		}
	}
	buf := make([]byte, frameLen)
	defer clear(buf)
	if _, err := io.ReadFull(rc, buf); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrIntegrity
	}
	nonce := shceChunkNonce(env.NoncePrefix, chunkIndex)
	aad := shceChunkAAD(ctxHash, chunkIndex, chunkIndex == numChunks-1)
	if _, err := gcm.Open(buf[:0], nonce[:], buf, aad[:]); err != nil {
		return ErrIntegrity
	}
	return nil
}

// CopyAndVerifyEncrypted streams an entire SHCE v1 ciphertext from src to dst
// while verifying the 48B header and authenticating every 1 MiB chunk with
// AES-256-GCM in O(1) memory. Used during safe node draining/migration.
func CopyAndVerifyEncrypted(ctx context.Context, kr *Keyring, env Envelope, src io.Reader, dst io.Writer) error {
	gcm, expectedHeader, ctxHash, numChunks, err := prepareDecryptContext(kr, env)
	if err != nil {
		return err
	}
	var hdr [SHCEHeaderSize]byte
	if _, err := io.ReadFull(src, hdr[:]); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrIntegrity
	}
	if subtle.ConstantTimeCompare(hdr[:], expectedHeader[:]) != 1 {
		return ErrIntegrity
	}
	if _, err := dst.Write(hdr[:]); err != nil {
		return err
	}
	frameBuf := make([]byte, SHCEFrameSize)
	plainBuf := make([]byte, SHCEChunkSize)
	defer clear(frameBuf)
	defer clear(plainBuf)

	for i := range numChunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		plainLen := shceChunkPlainLen(env.PlaintextSize, i)
		frameLen := plainLen + SHCEGCMTagSize
		if _, err := io.ReadFull(src, frameBuf[:frameLen]); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrIntegrity
		}
		nonce := shceChunkNonce(env.NoncePrefix, i)
		aad := shceChunkAAD(ctxHash, i, i == numChunks-1)
		if _, err := gcm.Open(plainBuf[:0], nonce[:], frameBuf[:frameLen], aad[:]); err != nil {
			return ErrIntegrity
		}
		if _, err := dst.Write(frameBuf[:frameLen]); err != nil {
			return err
		}
	}
	var extra [1]byte
	if n, err := src.Read(extra[:]); n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
		if n > 0 {
			return ErrIntegrity
		}
		return err
	}
	return nil
}
