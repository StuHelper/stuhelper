package wiki

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/yuin/goldmark/ast"
)

type snapshot struct {
	pages   map[string]*sourcePage
	paths   map[string]string
	ordered []*sourcePage
	images  map[string]*sourceImage
}

type sourcePage struct {
	app.WikiImportPage
	key, hash                   [32]byte
	edits                       []destination
	images                      []string
	assets                      map[string]string
	id, code, section, revision string
}
type destination struct {
	start, end    int
	key, fragment string
	image         bool
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func validPath(s string) bool {
	return s != "." && fs.ValidPath(s) && !strings.ContainsAny(s, "\\:?#") && strings.IndexFunc(s, unicode.IsControl) < 0
}
func validField(v string, max int) bool {
	return strings.TrimSpace(v) != "" && utf8.ValidString(v) && utf8.RuneCountInString(v) <= max && !strings.ContainsRune(v, 0)
}

func prepare(in app.WikiSnapshotInput) (*snapshot, error) {
	if !app.ValidSchoolSlug(in.SchoolSlug) || !validField(in.Reason, 500) || len(in.Pages) == 0 {
		return nil, errors.New("invalid wiki snapshot")
	}
	sections := map[string]bool{}
	for _, s := range in.Sections {
		if !slugPattern.MatchString(s.Slug) || len(s.Slug) > 64 || sections[s.Slug] || !validField(s.Names["zh-CN"], 200) || utf8.RuneCountInString(s.NavGroup) > 64 {
			return nil, errors.New("invalid wiki section")
		}
		sections[s.Slug] = true
	}
	snap := &snapshot{pages: map[string]*sourcePage{}, paths: map[string]string{}, images: map[string]*sourceImage{}}
	for k := range in.Images {
		if !validPath(k) {
			return nil, errors.New("invalid wiki image key")
		}
	}
	for _, p := range in.Pages {
		if !validField(p.SourceKey, 1024) || strings.TrimSpace(p.SourceKey) != p.SourceKey || snap.pages[p.SourceKey] != nil || !sections[p.SectionSlug] ||
			!validField(p.Title, 200) || !validField(p.Summary, 300) || (p.Slug != "" && (!slugPattern.MatchString(p.Slug) || len(p.Slug) > 96)) {
			return nil, errors.New("invalid or duplicate wiki page")
		}
		if p.SourcePath != "" {
			if !validPath(p.SourcePath) || snap.paths[p.SourcePath] != "" {
				return nil, errors.New("invalid or duplicate source path")
			}
			snap.paths[p.SourcePath] = p.SourceKey
		}
		snap.pages[p.SourceKey] = &sourcePage{WikiImportPage: p, key: sha256.Sum256([]byte(p.SourceKey))}
	}
	// Resolve every parent before writes. Walking each path is bounded by six,
	// even on an adversarial cycle or a reversed input order.
	ordered := map[string]bool{}
	for _, p := range in.Pages {
		var chain []*sourcePage
		for key := p.SourceKey; key != ""; {
			v := snap.pages[key]
			if v == nil || len(chain) >= 6 {
				return nil, errors.New("missing, cyclic or too deep wiki parent")
			}
			chain = append(chain, v)
			key = v.ParentSourceKey
		}
		for i := len(chain) - 1; i >= 0; i-- {
			v := chain[i]
			if !ordered[v.SourceKey] {
				snap.ordered = append(snap.ordered, v)
				ordered[v.SourceKey] = true
			}
		}
	}
	for _, p := range snap.ordered {
		if err := p.plan(snap, in); err != nil {
			return nil, fmt.Errorf("wiki source %q: %w", p.SourceKey, err)
		}
	}
	return snap, nil
}

func (p *sourcePage) resolve(raw string, isImage bool, s *snapshot) (destination, error) {
	v := destination{image: isImage}
	name, _, _ := strings.Cut(raw, "#")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery ||
		strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\\:") || strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
		return v, errors.New("unsafe source URL")
	}
	if u.Fragment != "" {
		if isImage || !utf8.ValidString(u.Fragment) || strings.IndexFunc(u.Fragment, unicode.IsControl) >= 0 {
			return v, errors.New("invalid fragment")
		}
		v.fragment = "#" + url.PathEscape(u.Fragment)
		if strings.ContainsAny(u.Fragment, "<>") || len(v.fragment) > 241 {
			return v, errors.New("invalid wiki anchor")
		}
	}
	resolved := path.Join(path.Dir(p.SourcePath), u.Path)
	if u.Path == "" && !isImage && u.Fragment != "" {
		v.key = p.SourceKey
		return v, nil
	}
	if u.Path == "" || !validPath(resolved) {
		return v, errors.New("source path outside snapshot")
	}
	if isImage {
		v.key = p.RelativeImages[name]
		if v.key == "" {
			v.key = resolved
		}
	} else {
		v.key = p.RelativeLinks[name]
		if v.key == "" {
			v.key = s.paths[resolved]
		}
		if s.pages[v.key] == nil {
			return v, errors.New("unknown relative link")
		}
	}
	return v, nil
}

// Goldmark's destinations are subslices of the source (including reference
// definitions). Match by identity, never by text. If a parser ever returns a
// copy, fail closed rather than replacing an identical URL in code or prose.
func (p *sourcePage) plan(s *snapshot, in app.WikiSnapshotInput) error {
	src := []byte(p.Markdown)
	root, err := parse(src)
	if err != nil {
		return err
	}
	spans := map[*byte]destination{}
	digests := map[string]string{}
	err = ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		var dest []byte
		image := false
		switch v := n.(type) {
		case *ast.Link:
			dest = v.Destination
			if external(plain(dest)) {
				return ast.WalkContinue, nil
			}
		case *ast.Image:
			dest = v.Destination
			image = true
		case *ast.AutoLink:
			if v.AutoLinkType != ast.AutoLinkEmail && !external(string(v.URL(src))) {
				return ast.WalkStop, errors.New("unsafe autolink")
			}
			return ast.WalkContinue, nil
		default:
			return ast.WalkContinue, nil
		}
		if len(dest) == 0 {
			return ast.WalkStop, errors.New("empty destination")
		}
		target, err := p.resolve(plain(dest), image, s)
		if err != nil {
			return ast.WalkStop, err
		}
		if image {
			if digests[target.key] == "" {
				if len(p.images) >= maxImages {
					return ast.WalkStop, errLimit
				}
				if s.images[target.key] == nil {
					file, ok := in.Images[target.key]
					if !ok {
						return ast.WalkStop, errors.New("missing image")
					}
					img, err := prepareImage(file, in.DownscaleOversizedImages)
					if err != nil {
						return ast.WalkStop, err
					}
					s.images[target.key] = img
				}
				img := s.images[target.key]
				digests[target.key] = img.original + ":" + img.name
				p.images = append(p.images, target.key)
			}
		}
		target.end = len(dest)
		if prev, ok := spans[&dest[0]]; ok && prev != target {
			return ast.WalkStop, errors.New("ambiguous reference")
		}
		spans[&dest[0]] = target
		return ast.WalkContinue, nil
	})
	if err != nil {
		return err
	}
	for i := range src {
		if d, ok := spans[&src[i]]; ok {
			d.start = i
			d.end += i
			p.edits = append(p.edits, d)
		}
	}
	// Account for the fixed-size canonical codes and UUIDs before touching storage.
	length := len(src)
	for _, d := range p.edits {
		length -= d.end - d.start
		if d.image {
			length += len("wiki-asset://") + 36
		} else {
			length += len("wiki://") + 10 + len(d.fragment)
		}
	}
	if length > maxMarkdown {
		return errLimit
	}
	if len(p.edits) != len(spans) {
		return errors.New("unsupported destination position")
	}
	encoded, err := json.Marshal(struct {
		Page    app.WikiImportPage
		Images  map[string]string
		Targets []string
	}{p.WikiImportPage, digests, p.targets()})
	if err != nil {
		return err
	}
	p.hash = sha256.Sum256(encoded)
	return nil
}

func (p *sourcePage) targets() []string {
	var keys []string
	for _, d := range p.edits {
		keys = append(keys, d.key)
	}
	return keys
}
func (p *sourcePage) rewrite(s *snapshot, assets map[string]string) (string, document, error) {
	var b strings.Builder
	prev := 0
	for _, d := range p.edits {
		if d.start < prev || d.end > len(p.Markdown) {
			return "", document{}, errors.New("overlapping wiki destinations")
		}
		b.WriteString(p.Markdown[prev:d.start])
		if d.image {
			b.WriteString("wiki-asset://" + assets[d.key])
		} else {
			b.WriteString("wiki://" + s.pages[d.key].code + d.fragment)
		}
		prev = d.end
	}
	b.WriteString(p.Markdown[prev:])
	body := normalizeLF(b.String())
	doc, err := render(body)
	return body, doc, err
}
