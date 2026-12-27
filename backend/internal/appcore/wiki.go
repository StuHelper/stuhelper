package appcore

import (
	"context"
	"errors"
)

// WikiSnapshotInput is an offline, trusted input. All paths are relative
// to one snapshot root. No source files or remote URLs are opened by the SDK.
type WikiSnapshotInput struct {
	SchoolSlug, ActorID, Reason           string
	Sections                              []WikiImportSection
	Pages                                 []WikiImportPage
	Images                                map[string]WikiImportImage
	DownscaleOversizedImages, MarkChecked bool
}
type WikiImportSection struct {
	Slug      string
	Names     map[string]string
	NavGroup  string
	SortOrder int32
}
type WikiImportPage struct {
	SourceKey, SourcePath, SectionSlug, CampusSlug, ParentSourceKey string
	SortOrder                                                       int32
	Title, Slug, Markdown, Summary                                  string
	// Optional overrides keyed by the raw Markdown destination without fragment.
	// Values refer to page SourceKeys or snapshot image keys respectively.
	RelativeLinks, RelativeImages map[string]string
}
type WikiImportImage struct {
	Filename string
	Data     []byte
}
type WikiImageDerivative struct {
	OriginalSHA256, DerivedSHA256                string
	OriginalWidth, OriginalHeight, Width, Height int
}
type WikiSnapshotStats struct {
	SectionsCreated, PagesCreated, PagesSkipped, ParentEdges, CrossSectionParentEdges             int
	LinksCreated, UniqueBlobs, PageImageAssets, DownscaledImages, TablesRendered, TableLineBreaks int
	Derivatives                                                                                   []WikiImageDerivative
}

type wikiImporter interface {
	ImportSnapshot(context.Context, *API, WikiSnapshotInput) (WikiSnapshotStats, error)
}

func ImportWikiSnapshot(ctx context.Context, a *API, in WikiSnapshotInput) (WikiSnapshotStats, error) {
	if a != nil {
		for _, ext := range a.extensions {
			if importer, ok := ext.(wikiImporter); ok {
				return importer.ImportSnapshot(ctx, a, in)
			}
		}
	}
	return WikiSnapshotStats{}, errors.New("wiki domain not available")
}
