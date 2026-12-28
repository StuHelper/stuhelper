package wiki

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PublishedReader struct {
	Pool *pgxpool.Pool
}

func evidenceRef(v sqlc.PublishedWikiEntriesRow) app.WikiEvidenceRef {
	return app.WikiEvidenceRef{
		WikiRevisionRef: app.WikiRevisionRef{PageID: v.PageID, RevisionID: v.RevisionID},
		ContentHash:     v.ContentHash, ParserVersion: v.ParserVersion, CampusSlug: v.CampusSlug, SectionID: v.SectionID,
	}
}

func publishedEntry(v sqlc.PublishedWikiEntriesRow) (app.PublishedWikiEntry, error) {
	entry := app.PublishedWikiEntry{
		WikiEvidenceRef: evidenceRef(v),
		ShortCode:       v.ShortCode, Title: v.Title, ParentID: v.ParentID, PublishedAt: v.PublishedAt.Time.UTC(),
	}
	if v.Slug != "" {
		entry.Aliases = []string{v.Slug}
	}
	err := json.Unmarshal(v.SectionNames, &entry.SectionNames)
	return entry, err
}

func (r PublishedReader) manifest(ctx context.Context, scope app.PublishedWikiScope) ([]sqlc.PublishedWikiEntriesRow, string, error) {
	// Check and the school fingerprint share one fresh snapshot. Release the
	// connection before decoding metadata, hashing, or returning to a caller.
	var rows []sqlc.PublishedWikiEntriesRow
	err := pgx.BeginTxFunc(ctx, r.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		rows, err = sqlc.New(tx).PublishedWikiEntries(ctx, sqlc.PublishedWikiEntriesParams{SchoolID: scope.SchoolID, ParserVersion: parserVersion})
		return err
	})
	if err != nil {
		return nil, "", err
	}
	section := strings.ToLower(scope.SectionID)
	filtered := rows[:0]
	hash := sha256.New()
	var buf []byte
	// SQL orders the entire school by page and revision. PostgreSQL text and
	// jsonb output cannot contain NUL, so field boundaries are unambiguous.
	for _, row := range rows {
		buf = buf[:0]
		for _, field := range [...]string{row.PageID, row.RevisionID, row.ContentHash, row.CampusSlug,
			row.SectionID, row.ShortCode, row.Title, row.Slug, row.ParentID} {
			buf = append(buf, field...)
			buf = append(buf, 0)
		}
		buf = append(buf, row.SectionNames...)
		buf = strconv.AppendInt(append(buf, 0), int64(row.ParserVersion), 10)
		buf = strconv.AppendInt(append(buf, 0), row.PublishedAt.Time.UnixMicro(), 10)
		hash.Write(append(buf, 0))

		if (scope.CampusSlug == "" || row.CampusSlug == "" || scope.CampusSlug == row.CampusSlug) &&
			(section == "" || section == row.SectionID) {
			filtered = append(filtered, row)
		}
	}
	return filtered, hex.EncodeToString(hash.Sum(nil)), nil
}

func (r PublishedReader) ListPublishedWiki(ctx context.Context, scope app.PublishedWikiScope) ([]app.PublishedWikiEntry, string, error) {
	rows, fingerprint, err := r.manifest(ctx, scope)
	if err != nil {
		return nil, "", err
	}
	entries := make([]app.PublishedWikiEntry, 0, len(rows))
	for _, row := range rows {
		entry, err := publishedEntry(row)
		if err != nil {
			return nil, "", err
		}
		entries = append(entries, entry)
	}
	return entries, fingerprint, nil
}

func (r PublishedReader) CheckPublishedWiki(ctx context.Context, scope app.PublishedWikiScope, refs []app.WikiEvidenceRef) (bool, string, error) {
	pending := make(map[app.WikiEvidenceRef]struct{}, len(refs))
	for _, ref := range refs {
		// PostgreSQL returns lowercase UUIDs. Placement and hash stay exact.
		ref.PageID = strings.ToLower(ref.PageID)
		ref.RevisionID = strings.ToLower(ref.RevisionID)
		ref.SectionID = strings.ToLower(ref.SectionID)
		pending[ref] = struct{}{}
	}
	if scope.Fingerprint == "" {
		if len(pending) == 0 {
			return true, "", nil
		}
		arg := sqlc.VerifyWikiEvidenceParams{SchoolID: scope.SchoolID, Campus: scope.CampusSlug, Section: scope.SectionID, ParserVersion: parserVersion}
		for ref := range pending {
			arg.Pages = append(arg.Pages, ref.PageID)
			arg.Revisions = append(arg.Revisions, ref.RevisionID)
		}
		rows, err := sqlc.New(r.Pool).VerifyWikiEvidence(ctx, arg)
		if err != nil {
			return false, "", err
		}
		for _, row := range rows {
			delete(pending, evidenceRef(sqlc.PublishedWikiEntriesRow(row)))
		}
		return len(pending) == 0, "", nil
	}
	rows, fingerprint, err := r.manifest(ctx, scope)
	if err != nil || fingerprint != scope.Fingerprint {
		return false, fingerprint, err
	}
	for _, row := range rows {
		if len(pending) == 0 {
			break
		}
		delete(pending, evidenceRef(row))
	}
	return len(pending) == 0, fingerprint, nil
}

func (r PublishedReader) LookupPublishedWiki(ctx context.Context, scope app.PublishedWikiScope, refs []app.WikiRevisionRef) ([]app.PublishedWikiPage, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	args := sqlc.VerifyWikiEvidenceParams{SchoolID: scope.SchoolID, Campus: scope.CampusSlug, Section: scope.SectionID, ParserVersion: parserVersion, WithBody: true}
	for _, ref := range refs {
		args.Pages = append(args.Pages, ref.PageID)
		args.Revisions = append(args.Revisions, ref.RevisionID)
	}
	rows, err := sqlc.New(r.Pool).VerifyWikiEvidence(ctx, args)
	if err != nil {
		return nil, err
	}
	pages := make([]app.PublishedWikiPage, 0, len(rows))
	for _, row := range rows {
		entry, err := publishedEntry(sqlc.PublishedWikiEntriesRow(row))
		if err != nil {
			return nil, err
		}
		doc, err := render(row.Markdown)
		if err != nil {
			return nil, err
		}
		page := app.PublishedWikiPage{PublishedWikiEntry: entry, Nodes: make([]app.PublishedWikiNode, len(doc.Nodes))}
		for i, n := range doc.Nodes {
			page.Nodes[i] = app.PublishedWikiNode{
				Index: n.Index, ParentIndex: n.ParentIndex, Type: n.Type, Text: n.Text, Level: n.Level, Anchor: n.Anchor,
				Ordered: n.Ordered, Start: n.Start, Checked: n.Checked, Align: n.Align, Language: n.Language, Alt: n.Alt,
				ShortCode: n.ShortCode, Fragment: n.Fragment,
			}
		}
		for _, h := range doc.TOC {
			page.TOC = append(page.TOC, app.PublishedWikiHeading(h))
		}
		pages = append(pages, page)
	}
	return pages, nil
}

func (r PublishedReader) ListUnverifiedRelatedPages(ctx context.Context, scope app.PublishedWikiScope, keyword string) ([]app.UnverifiedRelatedPage, error) {
	rows, err := sqlc.New(r.Pool).UnverifiedRelatedPages(ctx, sqlc.UnverifiedRelatedPagesParams{
		SchoolID: scope.SchoolID, Campus: scope.CampusSlug, Section: scope.SectionID, Keyword: strings.TrimSpace(keyword),
	})
	if err != nil {
		return nil, err
	}
	pages := make([]app.UnverifiedRelatedPage, len(rows))
	for i, row := range rows {
		pages[i] = app.UnverifiedRelatedPage{ShortCode: row.ShortCode, Title: row.Title, PublishedAt: row.PublishedAt.Time.UTC()}
	}
	return pages, nil
}
