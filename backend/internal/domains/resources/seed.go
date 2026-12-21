package resources

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (e *Extension) Seed(ctx context.Context, p *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		for i, c := range [][3]string{{"slides", "课件", "Slides"}, {"exams", "往年题", "Past exams"}, {"books", "教材", "Textbooks"}, {"exercises", "习题", "Exercises"}} {
			_, err := tx.Exec(ctx, `INSERT INTO core.resource_categories(school_id,slug,names,fields_schema,sort_order)
 SELECT id,$1,jsonb_build_object('zh-CN',$2::text,'en-US',$3::text),
 '[{"key":"year","type":"integer","names":{"zh-CN":"年份","en-US":"Year"},"filterable":true,"groupable":true},{"key":"completeness","type":"choice","names":{"zh-CN":"完整度","en-US":"Completeness"},"choices":["full","partial"],"filterable":true,"groupable":true}]',$4
 FROM core.schools WHERE slug IN ('east','west') ON CONFLICT DO NOTHING`, c[0], c[1], c[2], i)
			if err != nil {
				return err
			}
		}
		var sid, course, uid, category, dir string
		err := tx.QueryRow(ctx, `SELECT s.id::text,c.id::text,u.id::text,k.id::text FROM core.schools s JOIN core.courses c ON c.school_id=s.id JOIN core.resource_categories k ON k.school_id=s.id JOIN identity.users u ON u.username='admin' WHERE s.slug='east' AND c.course_code='MATH101' AND k.slug='slides'`).Scan(&sid, &course, &uid, &category)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO core.resource_directories(school_id,course_id,names) SELECT $1,$2,'{"zh-CN":"课堂笔记","en-US":"Lecture notes"}' WHERE NOT EXISTS(SELECT FROM core.resource_directories WHERE course_id=$2) RETURNING id::text`, sid, course).Scan(&dir)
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
		var key, blob, asset string
		err = tx.QueryRow(ctx, `WITH b AS (SELECT uuidv7() id) INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,mime_type,ref_count,state)
 SELECT id,'local','blobs/'||left($1,2)||'/'||id::text,$1,$2,'text/plain',1,'ready' FROM b RETURNING object_key,id::text`, fmt.Sprintf("%x", sha256.Sum256(data)), len(data)).Scan(&key, &blob)
		if err != nil {
			return err
		}
		if err = e.Storage.Put(ctx, key, f); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state) SELECT $1,id,'resource_file','lecture.txt',mime_type,size_bytes,sha256,'staging' FROM core.media_blobs WHERE id=$2 RETURNING id::text`, uid, blob).Scan(&asset)
		if err != nil {
			return err
		}
		v, err := save(ctx, tx, target{school: "east", sid: sid, uid: uid}, Edit{Metadata: Metadata{Title: "Limits and continuity", Origin: "original", Category: category}, Association: Association{Course: course, Directory: dir}, Assets: []string{asset}})
		if err != nil {
			return err
		}
		r, err := lock(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE core.resource_versions SET state='pending' WHERE id=$1", r.pending); err != nil {
			return err
		}
		return publish(ctx, tx, r)
	})
}
