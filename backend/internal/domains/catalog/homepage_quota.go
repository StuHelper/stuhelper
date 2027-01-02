package catalog

import (
	"context"
	"errors"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type bodyBatch struct {
	pool              *pgxpool.Pool
	site, id, missing string
	pinned            map[string]bool
}

type reservation struct {
	id, key   string
	uploading bool
}

// Reserve and establish the GC fence in a short transaction. No storage I/O
// happens under the singleton lock. A second writer waits outside PostgreSQL.
func (b *bodyBatch) reserve(ctx context.Context, arg sqlc.CreateMediaBlobParams, portrait string) (reservation, error) {
	for retry := 0; ; retry++ {
		var r reservation
		err := pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			quota, err := q.LockHomepageQuota(ctx)
			if err != nil {
				return err
			}
			d, err := q.GetBodyDigest(ctx, arg.Sha)
			if err == nil && d.State == "deleted" {
				if err := q.ExpireBodyPins(ctx, ""); err != nil {
					return err
				}
				if err := q.ReapBodyDigests(ctx, ""); err != nil {
					return err
				}
				quota, err = q.LockHomepageQuota(ctx)
				if err != nil {
					return err
				}
				d, err = q.GetBodyDigest(ctx, arg.Sha)
			}
			switch {
			case err == nil:
				if d.SizeBytes != arg.Size {
					return ErrInvalid
				}
				if d.State == "deleting" {
					// Remote deletion is unverified; keep bytes charged and fall back gracefully.
					return q.AddHomepageFallback(ctx)
				}
				if d.State != "ready" {
					return ErrConflict
				}
				r.id = d.Blob
			case errors.Is(err, pgx.ErrNoRows):
				if quota.UsedBytes > quota.QuotaBytes-arg.Size {
					if err := q.ExpireBodyPins(ctx, ""); err != nil {
						return err
					}
					if err := q.ReapBodyDigests(ctx, ""); err != nil {
						return err
					}
					quota, err = q.LockHomepageQuota(ctx)
					if err != nil {
						return err
					}
				}
				if quota.UsedBytes > quota.QuotaBytes-arg.Size {
					return q.AddHomepageFallback(ctx)
				}
				owner := ""
				if portrait != "" {
					r.id = portrait
					// A portrait from this invocation may still be in uploading state.
					row, err := q.LockMediaBlob(ctx, sqlc.LockMediaBlobParams{Sha: arg.Sha, Driver: arg.Driver, ProtectionClass: objectstore.ProtectionStandard})
					if err != nil {
						return err
					}
					if row.ID != portrait {
						return ErrConflict
					}
					if row.State == "uploading" {
						owner = b.id
					}
				} else {
					row, err := q.CreateMediaBlob(ctx, arg)
					if errors.Is(err, pgx.ErrNoRows) {
						old, err := q.LockMediaBlob(ctx, sqlc.LockMediaBlobParams{Sha: arg.Sha, Driver: arg.Driver, ProtectionClass: objectstore.ProtectionStandard})
						if err != nil {
							return err
						}
						if old.State != "ready" {
							return ErrConflict
						}
						r.id = old.ID
					} else if err != nil {
						return err
					} else {
						r.id, r.key, owner = row.ID, row.ObjectKey, b.id
					}
				}
				r.uploading = owner != ""
				if err := q.AddBodyDigest(ctx, sqlc.AddBodyDigestParams{Sha: arg.Sha, Size: arg.Size, Blob: r.id, Batch: owner}); err != nil {
					return err
				}
			default:
				return err
			}
			return q.PinBodyDigest(ctx, sqlc.PinBodyDigestParams{Site: b.site, Batch: b.id, Sha: arg.Sha})
		})
		if errors.Is(err, ErrConflict) && retry < 50 {
			select {
			case <-ctx.Done():
				return reservation{}, ctx.Err()
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		if err == nil && r.id != "" {
			b.pinned[arg.Sha] = true
		}
		return r, err
	}
}

func (b *bodyBatch) upload(ctx context.Context, e *Extension, arg sqlc.CreateMediaBlobParams, data []byte, portrait string, created *[]string) (string, error) {
	r, err := b.reserve(ctx, arg, portrait)
	if err != nil || !r.uploading {
		return r.id, err
	}
	if r.key != "" {
		*created = append(*created, r.id)
		if err = e.putHomepageImage(ctx, r.key, data); err != nil {
			check, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if _, statErr := e.Storage.Stat(check, r.key); errors.Is(statErr, objectstore.ErrNotFound) {
				b.missing = r.id
			}
			return "", err
		}
	}
	n, err := sqlc.New(b.pool).FinishBodyUpload(ctx, sqlc.FinishBodyUploadParams{Blob: r.id, Batch: b.id})
	if err == nil && n != 1 {
		err = ErrConflict
	}
	return r.id, err
}

func (b *bodyBatch) publish(ctx context.Context, q *sqlc.Queries, complete bool) error {
	if complete {
		if err := q.DropPreviousBodyPins(ctx, b.site); err != nil {
			return err
		}
		if err := q.RotateBodyPins(ctx, b.site); err != nil {
			return err
		}
	}
	n, err := q.PromoteBodyPins(ctx, b.id)
	if err == nil && n != int64(len(b.pinned)) {
		return ErrConflict
	}
	return err
}

func (b *bodyBatch) release(ctx context.Context) error {
	return pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.LockHomepageQuota(ctx); err != nil {
			return err
		}
		if err := q.ExpireBodyPins(ctx, b.id); err != nil {
			return err
		}
		if b.missing != "" {
			if err := q.MarkBlobDeleted(ctx, b.missing); err != nil {
				return err
			}
		}
		return q.ReapBodyDigests(ctx, b.missing)
	})
}
