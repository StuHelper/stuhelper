package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

type WikiSectionInfo struct {
	WikiSectionCount
	Status    string `json:"status" enum:"active,archived"`
	Revision  int32  `json:"revision"`
	New       int    `json:"new_count"`
	Published int    `json:"published_count"`
	Hidden    int    `json:"hidden_count"`
	Removed   int    `json:"removed_count"`
}
type WikiAdminSections struct {
	Items []WikiSectionInfo `json:"items" nullable:"false"`
}
type createSectionInput struct {
	SchoolPath
	WikiKey
	Body struct {
		app.ReasonInput
		Slug  string            `json:"slug" pattern:"^[a-z0-9][a-z0-9-]{0,63}$"`
		Names map[string]string `json:"names"`
		Nav   string            `json:"nav_group,omitempty" maxLength:"64"`
		Sort  int32             `json:"sort_order,omitempty"`
	}
}
type updateSectionInput struct {
	WikiPrivatePath
	WikiKey
	Body struct {
		app.ReasonInput
		Expected int32             `json:"expected_section_revision" minimum:"1"`
		Names    map[string]string `json:"names,omitempty"`
		Nav      *string           `json:"nav_group,omitempty" maxLength:"64"`
		Sort     *int32            `json:"sort_order,omitempty"`
		Status   string            `json:"status,omitempty" enum:"active,archived"`
	}
}
type WikiSectionResult struct {
	ID       string `json:"id" format:"uuid"`
	Revision int32  `json:"revision"`
}

type WikiModerationSections struct {
	Items []moderation.ModerationSection `json:"items" nullable:"false"`
}

func sectionLabels(ctx context.Context, q *sqlc.Queries, school string, groups []string) ([]moderation.ModerationSection, error) {
	return app.DecodeRows[moderation.ModerationSection](q.WikiModerationSections(ctx, sqlc.WikiModerationSectionsParams{School: school, Groups: groups}))
}

func (r routes) moderationSections(ctx context.Context, in *SchoolPath) (*output[WikiModerationSections], error) {
	var out WikiModerationSections
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		s, err := app.SessionGrantsInTx(ctx, tx)
		if err != nil {
			return err
		}
		var groups []string
		if s.Allows(manage, app.ModuleScope(in.School, "", "wiki")) {
			groups = []string{"*"}
		} else {
			// Sections are school-wide. Each matching campus grant contributes
			// only its own group, never the scope of another binding.
			for _, g := range s.Grants {
				if g.Permission != "moderation.decide" && g.Permission != moderate {
					continue
				}
				target := app.ModuleScope(in.School, g.Campus, "wiki")
				target.GroupID = g.GroupID
				if app.ValidBindingScope(g.Scope) && app.ValidBindingScope(target) && app.Covers(g.Scope, target) {
					groups = append(groups, g.GroupID)
				}
			}
		}
		if len(groups) == 0 {
			return app.Forbidden()
		}
		out.Items, err = sectionLabels(ctx, sqlc.New(tx), in.School, groups)
		return err
	})
	return reply(out, err)
}

func (r routes) adminSections(ctx context.Context, in *SchoolPath) (*output[WikiAdminSections], error) {
	var out WikiAdminSections
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		s, err := app.SessionGrantsInTx(ctx, tx)
		if err != nil {
			return err
		}
		if !s.Allows(manage, app.ModuleScope(in.School, "", "wiki")) {
			return app.Forbidden()
		}
		out.Items, err = app.DecodeRows[WikiSectionInfo](sqlc.New(tx).WikiAdminSections(ctx, in.School))
		return err
	})
	return reply(out, err)
}
func sectionNames(names map[string]string, nav string) ([]byte, error) {
	if len(names) > 32 || !utf8.ValidString(nav) || utf8.RuneCountInString(nav) > 64 || !validField(names["zh-CN"], 200) || strings.ContainsRune(nav, 0) {
		return nil, app.Invalid()
	}
	for k, v := range names {
		if !validField(k, 40) || v != "" && !validField(v, 200) {
			return nil, app.Invalid()
		}
	}
	return json.Marshal(names)
}
func (r routes) createSection(ctx context.Context, in *createSectionInput) (*output[WikiSectionResult], error) {
	b := in.Body
	names, err := sectionNames(b.Names, b.Nav)
	if err != nil {
		return nil, err
	}
	uid := app.Current(ctx).ID
	target := app.ModuleScope(in.School, "", "wiki")
	opts := r.replay(ctx, "section.create", in.Key, in)
	var school string
	opts.Authorize = func(tx pgx.Tx) error {
		school, err = lockSchool(ctx, tx, in.School)
		if err != nil {
			return err
		}
		_, err = app.AuthorizeInTx(ctx, tx, manage, target, b.Reason)
		return err
	}
	return reply(app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (WikiSectionResult, error) {
		row, err := sqlc.New(tx).WikiImportSection(ctx, sqlc.WikiImportSectionParams{School: school, Slug: b.Slug, Names: names, NavGroup: b.Nav, SortOrder: b.Sort})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !row.Created {
			return WikiSectionResult{}, app.Conflict()
		}
		if err != nil {
			return WikiSectionResult{}, err
		}
		out := WikiSectionResult{row.ID, 1}
		return out, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: "wiki.section.create", Kind: "wiki_section", Target: row.ID, Scope: target, Reason: b.Value(), After: out})
	}))
}
func (r routes) updateSection(ctx context.Context, in *updateSectionInput) (*output[WikiSectionResult], error) {
	b := in.Body
	uid := app.Current(ctx).ID
	target := app.ModuleScope(in.School, "", "wiki")
	opts := r.replay(ctx, "section.update", in.Key, in)
	var w WikiSectionInfo
	opts.Authorize = func(tx pgx.Tx) error {
		school, err := lockSchool(ctx, tx, in.School)
		if err != nil {
			return err
		}
		w, err = app.DecodeRow[WikiSectionInfo](sqlc.New(tx).WikiLockSection(ctx, sqlc.WikiLockSectionParams{School: school, Section: in.ID}))
		if err != nil {
			return err
		}
		_, err = app.AuthorizeInTx(ctx, tx, manage, target, b.Reason)
		return err
	}
	return reply(app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (WikiSectionResult, error) {
		q := sqlc.New(tx)
		out := WikiSectionResult{w.ID, w.Revision + 1}
		if w.Revision != b.Expected {
			return out, app.Conflict()
		}
		if b.Status == "archived" {
			busy, err := q.WikiSectionBusy(ctx, w.ID)
			if err != nil {
				return out, err
			}
			if busy {
				return out, app.Conflict()
			}
		}
		before := w
		if b.Names != nil {
			w.Names = b.Names
		}
		if b.Nav != nil {
			w.NavGroup = *b.Nav
		}
		if b.Sort != nil {
			w.SortOrder = int(*b.Sort)
		}
		if b.Status != "" {
			w.Status = b.Status
		}
		names, err := sectionNames(w.Names, w.NavGroup)
		if err != nil {
			return out, err
		}
		if err = q.WikiUpdateSection(ctx, sqlc.WikiUpdateSectionParams{Section: w.ID, Names: names, Nav: w.NavGroup, SortOrder: int32(w.SortOrder), Status: w.Status}); err != nil {
			return out, err
		}
		w.Revision++
		return out, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: "wiki.section.update", Kind: "wiki_section", Target: w.ID, Scope: target, Reason: b.Value(), Before: before, After: w})
	}))
}
