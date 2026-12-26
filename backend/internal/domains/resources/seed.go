package resources

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (e *Extension) Seed(ctx context.Context, p *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		for i, c := range [][3]string{{"slides", "课件", "Slides"}, {"exams", "往年题", "Past exams"}, {"books", "教材", "Textbooks"}, {"exercises", "习题", "Exercises"}} {
			err := q.SeedResourceCategory(ctx, sqlc.SeedResourceCategoryParams{Slug: c[0], Zh: c[1], En: c[2], SortOrder: int32(i)})
			if err != nil {
				return err
			}
		}

		row, err := q.ResourceSeedIDs(ctx)
		sid, course, uid, category := row.SchoolID, row.CourseID, row.UserID, row.CategoryID
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		dir, err := q.SeedResourceDirectory(ctx, sqlc.SeedResourceDirectoryParams{School: sid, Course: course})
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if e.Storage.Validate() != nil || e.Storage.Kind() != "local" {
			return nil
		}
		data := []byte("Limits and continuity\n\nLecture 1: an introduction to calculus.\n")
		f, err := os.CreateTemp("", "stuhelper-seed-")
		if err != nil {
			return err
		}
		defer func() { _ = os.Remove(f.Name()) }()
		defer func() { _ = f.Close() }()
		if _, err = f.Write(data); err != nil {
			return err
		}

		blobRow, err := q.SeedResourceBlob(ctx, sqlc.SeedResourceBlobParams{Sha: fmt.Sprintf("%x", sha256.Sum256(data)), Size: int64(len(data))})
		key, blob := blobRow.ObjectKey, blobRow.ID
		if err != nil {
			return err
		}
		if err = e.Storage.Put(ctx, key, f); err != nil {
			return err
		}
		asset, err := q.SeedResourceAsset(ctx, sqlc.SeedResourceAssetParams{Uid: uid, Blob: blob})
		if err != nil {
			return err
		}
		v, err := save(ctx, tx, target{school: "east", sid: sid, uid: uid}, Edit{Access: "public", Metadata: Metadata{Title: "Limits and continuity", Origin: "known", Source: "StuHelper demo", Category: category}, Association: Association{Course: course, Directory: dir}, Assets: []string{asset}})
		if err != nil {
			return err
		}
		r, err := lock(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		if err = q.MarkSeedVersionPending(ctx, r.pending); err != nil {
			return err
		}
		return publish(ctx, tx, r)
	})
}
