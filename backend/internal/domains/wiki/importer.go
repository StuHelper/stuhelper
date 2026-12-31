package wiki

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type importTx struct {
	*snapshot
	blobWriter
	tx     pgx.Tx
	q      *sqlc.Queries
	school string
	stats  app.WikiSnapshotStats
}

func (e *Extension) ImportSnapshot(ctx context.Context, a *app.API, in app.WikiSnapshotInput) (app.WikiSnapshotStats, error) {
	var zero app.WikiSnapshotStats
	if in.ActorID == "" {
		in.ActorID = app.CurrentSession(ctx).ID
	}
	if in.ActorID == "" {
		return zero, errors.New("wiki import requires an audit principal")
	}
	snap, err := prepare(in)
	if err != nil {
		return zero, err
	}
	job := importTx{snapshot: snap, blobWriter: blobWriter{Store: e.Storage}}
	var committing bool
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		job.tx, job.q = tx, sqlc.New(tx)
		if err := app.LockUserInTx(ctx, tx, in.ActorID, app.UserActiveOnly); err != nil {
			return err
		}
		school, err := app.DecodeRow[struct{ ID, Status string }](job.q.LockSchool(ctx, in.SchoolSlug))
		if err != nil {
			return err
		}
		if school.Status != "active" {
			return errors.New("inactive wiki school")
		}
		job.school = school.ID
		if err = job.reserve(ctx, in); err != nil {
			return err
		}
		if err = job.attach(ctx); err != nil {
			return err
		}
		for _, p := range job.ordered {
			if p.revision == "" {
				continue
			}
			if err = job.publish(ctx, p, in.MarkChecked); err != nil {
				return fmt.Errorf("publish wiki source %q: %w", p.SourceKey, err)
			}
			if err = a.NotifyContentLifecycle(ctx, tx, app.ContentLifecycleEvent{
				Module: "wiki", Action: "import", SchoolID: job.school, TargetKind: "wiki_page",
				TargetID: p.id, RevisionID: p.revision, AuthorID: in.ActorID,
			}); err != nil {
				return err
			}
		}
		if job.stats.PagesCreated+job.stats.SectionsCreated > 0 {
			scope := app.SchoolScope(in.SchoolSlug)
			scope.Module = "wiki"
			if err = app.InsertAudit(ctx, tx, in.ActorID, app.AuditEvent{Action: "wiki.import", Kind: "school", Target: job.school,
				Scope: scope, Reason: strings.TrimSpace(in.Reason), After: struct {
					app.WikiSnapshotStats
					Checked bool `json:"mark_checked"`
				}{job.stats, in.MarkChecked}}); err != nil {
				return err
			}
		}
		committing = true
		return nil
	})
	if err != nil {
		// Only delete keys minted by this attempt, never a reused blob. Do not
		// delete on an ambiguous commit (a lost acknowledgement may mean success).
		if !committing || errors.Is(err, pgx.ErrTxCommitRollback) {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			for _, key := range job.created {
				err = errors.Join(err, e.Storage.Delete(cleanup, key))
			}
		}
		return zero, err
	}
	return job.stats, nil
}

func (j *importTx) reserve(ctx context.Context, in app.WikiSnapshotInput) error {
	sections := map[string]string{}
	for _, s := range in.Sections {
		names, err := json.Marshal(s.Names)
		if err != nil {
			return err
		}
		section, err := j.q.WikiImportSection(ctx, sqlc.WikiImportSectionParams{School: j.school, Slug: s.Slug, Names: names, NavGroup: s.NavGroup, SortOrder: s.SortOrder})
		if err != nil {
			return err
		}
		sections[s.Slug] = section.ID
		if section.Created {
			j.stats.SectionsCreated++
		}
	}
	for _, p := range j.ordered {
		item, err := j.q.WikiImportItem(ctx, sqlc.WikiImportItemParams{School: j.school, SourceKey: p.key[:]})
		if err == nil {
			if !bytes.Equal(item.SourceHash, p.hash[:]) {
				return fmt.Errorf("wiki source %q changed after import", p.SourceKey)
			}
			p.id, p.code, p.section = item.ID, item.ShortCode, item.SectionID
			j.stats.PagesSkipped++
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		p.section = sections[p.SectionSlug]
		arg := sqlc.WikiImportPageParams{School: j.school, Section: p.section, Campus: p.CampusSlug, SortOrder: p.SortOrder}
		if parent := j.pages[p.ParentSourceKey]; parent != nil {
			arg.Parent = parent.id
			j.stats.ParentEdges++
			if parent.section != p.section {
				j.stats.CrossSectionParentEdges++
			}
		}
		p.id, err = number.Insert(ctx, j.tx, "wiki_pages_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
			arg.Code = code
			row, err := sqlc.New(sp).WikiImportPage(ctx, arg)
			p.revision, p.code = row.ActiveRevisionID, code
			return row.ID, err
		})
		if err != nil {
			return fmt.Errorf("reserve wiki source %q: %w", p.SourceKey, err)
		}
		j.stats.PagesCreated++
	}
	return nil
}

// Lock all reusable objects in the UUID order used by media release and
// expiry. Missing objects are created in digest order without acquiring
// additional locks on existing rows if a concurrent import wins the insert.
func (j *importTx) attach(ctx context.Context) error {
	type reference struct {
		page *sourcePage
		name string
	}
	refs := map[string][]reference{}
	files := map[string]*sourceImage{}
	for _, p := range j.ordered {
		if p.revision == "" {
			continue
		}
		p.assets = map[string]string{}
		for _, key := range p.images {
			img := j.images[key]
			refs[img.SHA256] = append(refs[img.SHA256], reference{p, img.name})
			files[img.SHA256] = img
		}
	}
	digests := slices.Sorted(maps.Keys(refs))
	if len(digests) == 0 {
		return nil
	}
	existing, err := j.q.WikiLockImportBlobs(ctx, sqlc.WikiLockImportBlobsParams{
		Driver: j.Kind(), ProtectionClass: j.ProtectionClassFor("wiki_image"), Digests: digests,
	})
	if err != nil {
		return err
	}
	locked := make(map[string]string, len(existing))
	for _, b := range existing {
		if b.State != "ready" {
			return app.Conflict()
		}
		locked[b.Sha256] = b.ID
	}
	for _, sha := range digests {
		img := files[sha]
		before := len(j.created)
		blob := locked[sha]
		if blob == "" {
			blob, err = j.put(ctx, j.tx, img)
			if err != nil {
				return err
			}
		}
		j.stats.UniqueBlobs++
		if img.derivative != nil {
			j.stats.DownscaledImages++
			j.stats.Derivatives = append(j.stats.Derivatives, *img.derivative)
		}
		for _, ref := range refs[sha] {
			p := ref.page
			if p.assets[sha] != "" {
				continue
			}
			asset, err := j.q.CreateSystemMediaAsset(ctx, sqlc.CreateSystemMediaAssetParams{Blob: blob, SchoolID: j.school, Purpose: "wiki_image", Module: "wiki", TargetID: p.id, Filename: ref.name, Mime: img.ContentType})
			if err != nil {
				return err
			}
			p.assets[sha] = asset
			j.stats.PageImageAssets++
		}
		if len(j.created) > before && j.ProtectionClassFor("wiki_image") == objectstore.ProtectionRestricted {
			if err = j.EnqueueReplicateBlobTx(ctx, j.tx, blob); err != nil {
				return err
			}
		}
	}
	return nil
}

func (j *importTx) publish(ctx context.Context, p *sourcePage, checked bool) error {
	// Parents reserved in this import are visible by now. Include the actual
	// ancestors of reused pages and the whole newly reserved subtree.
	if parent := j.pages[p.ParentSourceKey]; parent != nil && parent.revision == "" {
		if err := validateLocation(ctx, j.q, sqlc.WikiCanMoveParams{School: j.school, Section: p.section, Parent: parent.id, Page: p.id}); err != nil {
			return err
		}
	}
	assets := map[string]string{}
	images := map[string]*sourceImage{}
	for _, key := range p.images {
		assets[key] = p.assets[j.images[key].SHA256]
		images[assets[key]] = j.images[key]
	}
	body, doc, err := p.rewrite(j.snapshot, assets)
	if err != nil {
		return err
	}
	if len(doc.Assets) != len(p.assets) {
		return errors.New("wiki image binding mismatch")
	}
	hash := sha256.Sum256([]byte(body))
	arg := sqlc.WikiImportRevisionParams{Page: p.id, Revision: p.revision, Title: p.Title, Slug: p.Slug, Markdown: body, Summary: p.Summary, Hash: hash[:]}
	if added, removed := lineStats("", body); added != nil {
		arg.Added = pgtype.Int4{Int32: *added, Valid: true}
		arg.Removed = pgtype.Int4{Int32: *removed, Valid: true}
	}
	if err = j.q.WikiImportRevision(ctx, arg); err != nil {
		return err
	}
	if err = j.q.WikiImportControl(ctx, sqlc.WikiImportControlParams{Page: p.id, Revision: p.revision, Checked: checked}); err != nil {
		return err
	}
	for _, asset := range doc.Assets {
		img := images[asset]
		if err = j.q.WikiImportImage(ctx, sqlc.WikiImportImageParams{Page: p.id, Revision: p.revision, Asset: asset, Width: int32(img.Width), Height: int32(img.Height)}); err != nil {
			return err
		}
	}
	if err = indexPage(ctx, j.q, sqlc.IndexWikiPageParams{Page: p.id, Revision: p.revision, Code: p.code, Title: p.Title}, doc); err != nil {
		return err
	}
	j.stats.LinksCreated += len(doc.Links)
	j.stats.TablesRendered += doc.Tables
	j.stats.TableLineBreaks += doc.Breaks
	return j.q.RecordWikiImport(ctx, sqlc.RecordWikiImportParams{School: j.school, SourceKey: p.key[:], SourceHash: p.hash[:], Page: p.id, Revision: p.revision})
}
