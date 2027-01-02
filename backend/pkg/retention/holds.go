// Package retention manages media preservation inside an authorized case transaction.
// The caller owns case authorization and must commit its audit record in the same transaction.
package retention

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Keyring interface {
	WrapDEK([32]byte, [32]byte) (string, [objectstore.SHCEWrappedDEKSize]byte, error)
	UnwrapDEK(string, []byte, [32]byte) ([32]byte, error)
}
type Hold struct {
	ID, Scope, ObjectKey, CaseRef, Basis, Purpose, EndCondition string
	ReviewAt, ExpiresAt                                         time.Time
	Assets                                                      []string
	// Event evidence must be the approved domain snapshot, never an async job.
	Evidence json.RawMessage
}

var ErrMismatch = errors.New("missing or inconsistent retention evidence")

func (h Hold) match() sqlc.MatchMediaHoldParams {
	return sqlc.MatchMediaHoldParams{ID: h.ID, Scope: h.Scope, ObjectKey: h.ObjectKey, CaseRef: h.CaseRef, Basis: h.Basis, Purpose: h.Purpose, EndCondition: h.EndCondition, ReviewAt: pgtype.Timestamptz{Time: h.ReviewAt, Valid: true}, ExpiresAt: pgtype.Timestamptz{Time: h.ExpiresAt, Valid: true}}
}
func (h Hold) binding() [32]byte {
	data, _ := json.Marshal([]string{"media-hold-v1", h.ID, h.Scope, h.ObjectKey, h.CaseRef})
	return sha256.Sum256(data)
}
func aead(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Preserve accepts an immutable source snapshot, including a tombstone for a lost version.
// Take asset and then blob locks in UUID order before rechecking any content claim.
func Preserve(ctx context.Context, tx pgx.Tx, keys Keyring, h Hold) error {
	q := sqlc.New(tx)
	if h.Scope == "content" && len(h.Assets) == 0 || len(h.Assets) == 0 && len(h.Evidence) == 0 || h.ReviewAt.IsZero() || h.ExpiresAt.IsZero() {
		return ErrMismatch
	}
	if len(h.Assets) > 0 {
		rows, err := q.LockHoldAssets(ctx, h.Assets)
		if err != nil {
			return err
		}
		if len(rows) != len(h.Assets) {
			return ErrMismatch
		}
		blobs := make([]string, len(rows))
		for i, row := range rows {
			blobs[i] = row.BlobID
		}
		if err = q.LockHoldBlobs(ctx, blobs); err != nil {
			return err
		}
	}
	m := h.match()
	p := sqlc.InsertMediaHoldParams{ID: m.ID, Scope: m.Scope, ObjectKey: m.ObjectKey, CaseRef: m.CaseRef, Basis: m.Basis, Purpose: m.Purpose, EndCondition: m.EndCondition, ReviewAt: m.ReviewAt, ExpiresAt: m.ExpiresAt}
	if len(h.Evidence) > 0 {
		if keys == nil || !json.Valid(h.Evidence) || bytes.Equal(bytes.TrimSpace(h.Evidence), []byte("null")) {
			return ErrMismatch
		}
		var key [32]byte
		defer clear(key[:])
		rand.Read(key[:])
		aad := h.binding()
		id, wrapped, err := keys.WrapDEK(key, aad)
		if err != nil {
			return err
		}
		box, err := aead(key[:])
		if err != nil {
			return err
		}
		p.KeyID = id
		p.EvidenceEnc = box.Seal(wrapped[:], nil, h.Evidence, aad[:])
	}
	n, err := q.InsertMediaHold(ctx, p)
	if err != nil {
		return err
	}
	if n == 1 && len(h.Assets) > 0 {
		if err := q.InsertMediaPins(ctx, sqlc.InsertMediaPinsParams{ID: h.ID, Assets: h.Assets}); err != nil {
			return err
		}
	}
	return Verify(ctx, tx, keys, h)
}

// Verify compares metadata, all pins and authenticated evidence, including on retries.
func Verify(ctx context.Context, db sqlc.DBTX, keys Keyring, h Hold) error {
	row, err := sqlc.New(db).MatchMediaHold(ctx, h.match())
	if err != nil {
		return err
	}
	if !slices.Equal(slices.Sorted(slices.Values(h.Assets)), row.Assets) {
		return ErrMismatch
	}
	if len(h.Evidence) == 0 && len(row.EvidenceEnc) == 0 {
		return nil
	}
	const size = objectstore.SHCEWrappedDEKSize
	if len(row.EvidenceEnc) <= size || keys == nil {
		return ErrMismatch
	}
	aad := h.binding()
	key, err := keys.UnwrapDEK(row.KeyID, row.EvidenceEnc[:size], aad)
	if err != nil {
		return err
	}
	defer clear(key[:])
	box, err := aead(key[:])
	if err != nil {
		return err
	}
	plain, err := box.Open(nil, nil, row.EvidenceEnc[size:], aad[:])
	defer clear(plain)
	if err != nil || !bytes.Equal(plain, h.Evidence) {
		return ErrMismatch
	}
	return nil
}

// Capture freezes only the business record. In particular no replay expiry is updated.
func Capture(ctx context.Context, tx pgx.Tx, keys Keyring, h Hold, replayScope, replayKey string) error {
	var err error
	switch h.Scope {
	case "audit":
		h.Evidence, err = sqlc.New(tx).FreezeAudit(ctx, h.ObjectKey)
	case "replay":
		h.Evidence, err = sqlc.New(tx).FreezeReplay(ctx, sqlc.FreezeReplayParams{Scope: replayScope, ReplayKey: replayKey})
	}
	if err != nil {
		return err
	}
	return Preserve(ctx, tx, keys, h)
}

func Release(ctx context.Context, tx pgx.Tx, id, caseRef string) error {
	n, err := sqlc.New(tx).ReleaseMediaHold(ctx, sqlc.ReleaseMediaHoldParams{ID: id, CaseRef: caseRef})
	if err == nil && n != 1 {
		return ErrMismatch
	}
	return err
}
