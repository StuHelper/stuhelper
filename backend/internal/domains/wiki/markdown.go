package wiki

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	ext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const (
	maxMarkdown        = 256 << 10
	maxNodes           = 20000
	maxDepth           = 64
	maxImages          = 40
	maxFragmentRunes   = 240
	maxEncodedFragment = maxFragmentRunes * utf8.UTFMax * 3
	parserVersion      = 1
)

var (
	markdown   = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList))
	wikiLink   = regexp.MustCompile(`^wiki://([1-9][0-9]{9})(?:#([^\s#<>]+))?$`)
	wikiAsset  = regexp.MustCompile(`^wiki-asset://([a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)
	tableBreak = regexp.MustCompile(`(?i)^<br ?/?>$`)
	language   = regexp.MustCompile(`^[a-zA-Z0-9_+.-]{1,48}$`)
	errLimit   = errors.New("wiki markdown exceeds limits")
)

type WikiNode struct {
	Index       int    `json:"index"`
	ParentIndex int    `json:"parent_index"`
	Type        string `json:"type" enum:"document,heading,paragraph,text,line_break,emphasis,strong,strikethrough,blockquote,list,list_item,task,code,code_block,rule,table,table_header,table_row,table_cell,link,wiki_link,image"`
	Text        string `json:"text,omitempty"`
	Level       int    `json:"level,omitempty"`
	Anchor      string `json:"anchor,omitempty"`
	Ordered     bool   `json:"ordered,omitempty"`
	Start       int    `json:"start,omitempty"`
	Checked     *bool  `json:"checked,omitempty"`
	Align       string `json:"align,omitempty"`
	Href        string `json:"href,omitempty"`
	ShortCode   string `json:"short_code,omitempty"`
	Fragment    string `json:"fragment,omitempty"`
	AssetID     string `json:"asset_id,omitempty"`
	Alt         string `json:"alt,omitempty"`
	Language    string `json:"language,omitempty"`
}

type WikiHeading struct {
	Level  int    `json:"level"`
	Anchor string `json:"anchor"`
	Text   string `json:"text"`
}

type link struct{ Code, Fragment string }
type document struct {
	Nodes          []WikiNode
	TOC            []WikiHeading
	Text           string
	Links          []link   // Ordered occurrences for wiki_links.position, including self-links.
	Codes, Assets  []string // Unique targets in first-use order for resolution.
	Tables, Breaks int
}

func parse(src []byte) (ast.Node, error) {
	if len(src) == 0 || len(src) > maxMarkdown || !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 {
		return nil, errLimit
	}
	root := markdown.Parser().Parse(text.NewReader(src))
	depth, count, destinations := 0, 0, 0
	err := ast.Walk(root, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter {
			depth++
			count++
			// Reference definitions can amplify a short source into gigabytes of repeated URLs.
			switch n := node.(type) {
			case *ast.Link:
				destinations += len(n.Destination)
			case *ast.Image:
				destinations += len(n.Destination)
			}
		} else {
			depth--
		}
		if depth > maxDepth || count > maxNodes || destinations > 4*maxMarkdown {
			return ast.WalkStop, errLimit
		}
		return ast.WalkContinue, nil
	})
	return root, err
}

func external(raw string) bool {
	if strings.ContainsAny(raw, "\\<>") || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Hostname() != "" && u.User == nil
	case "mailto":
		return u.Opaque != "" && !strings.Contains(strings.ToLower(raw), "%0a") && !strings.Contains(strings.ToLower(raw), "%0d")
	}
	return false
}

func plain(v []byte) string { return html.UnescapeString(string(util.UnescapePunctuations(v))) }

func label(n ast.Node, src []byte) string {
	var s strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch v := c.(type) {
		case *ast.Text:
			s.WriteString(plain(v.Value(src)))
		case *ast.String:
			s.Write(v.Value)
		case *ast.AutoLink:
			s.Write(v.Label(src))
		default:
			s.WriteString(label(c, src))
		}
	}
	return s.String()
}

type anchors map[string]int

func validFragment(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxFragmentRunes &&
		strings.IndexFunc(s, unicode.IsControl) < 0 && !strings.ContainsAny(s, "<>")
}

func (a anchors) unique(title string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' {
			if sep && b.Len() != 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			sep = false
		} else {
			sep = true
		}
	}
	base := b.String()
	if len(base) > 256 {
		end := 256
		for !utf8.RuneStart(base[end]) {
			end--
		}
		base = strings.TrimRight(base[:end], "-")
	}
	if utf8.RuneCountInString(base) > maxFragmentRunes {
		base = strings.TrimRight(string([]rune(base)[:maxFragmentRunes]), "-")
	}
	if base == "" {
		base = "section"
	}
	key := base
	for a[key] > 0 {
		a[base]++
		suffix := "-" + strconv.Itoa(a[base])
		stem := []rune(base)
		key = strings.TrimRight(string(stem[:min(len(stem), maxFragmentRunes-len(suffix))]), "-") + suffix
	}
	a[key] = 1
	return key
}

func render(body string) (document, error) {
	src := []byte(body)
	root, err := parse(src)
	if err != nil {
		return document{}, err
	}
	d := document{TOC: []WikiHeading{}}
	var projection strings.Builder
	ids := anchors{}
	codes, assets := map[string]bool{}, map[string]bool{}
	push := func(n WikiNode) error {
		if len(d.Nodes) >= maxNodes {
			return errLimit
		}
		n.Index = len(d.Nodes)
		d.Nodes = append(d.Nodes, n)
		projection.WriteString(n.Text)
		projection.WriteString(n.Alt)
		return nil
	}
	var visit func(ast.Node, int, bool) error
	visit = func(n ast.Node, parent int, inCell bool) error {
		node := WikiNode{ParentIndex: parent, Index: len(d.Nodes)}
		leaf, br := false, false
		switch v := n.(type) {
		case *ast.Document:
			node.Type = "document"
		case *ast.Paragraph, *ast.TextBlock:
			node.Type = "paragraph"
		case *ast.Heading:
			title := label(v, src)
			node.Type = "heading"
			node.Level = v.Level
			node.Anchor = ids.unique(title)
			d.TOC = append(d.TOC, WikiHeading{node.Level, node.Anchor, title})
		case *ast.Text:
			node.Type = "text"
			node.Text = plain(v.Value(src))
			br = v.HardLineBreak()
			if v.SoftLineBreak() {
				node.Text += "\n"
			}
		case *ast.String:
			node.Type = "text"
			node.Text = string(v.Value)
		case *ast.Emphasis:
			node.Type = "emphasis"
			if v.Level == 2 {
				node.Type = "strong"
			}
		case *ast.Blockquote:
			node.Type = "blockquote"
		case *ast.List:
			node.Type = "list"
			node.Ordered = v.IsOrdered()
			if node.Ordered {
				node.Start = v.Start
			}
		case *ast.ListItem:
			node.Type = "list_item"
		case *ext.TaskCheckBox:
			node.Type = "task"
			node.Checked = &v.IsChecked
		case *ext.Strikethrough:
			node.Type = "strikethrough"
		case *ast.ThematicBreak:
			node.Type = "rule"
		case *ast.CodeSpan:
			node.Type = "code"
			leaf = true
			var b strings.Builder
			for c := v.FirstChild(); c != nil; c = c.NextSibling() {
				b.Write(c.(*ast.Text).Value(src))
			}
			node.Text = strings.ReplaceAll(b.String(), "\n", " ")
		case *ast.FencedCodeBlock:
			node.Type = "code_block"
			node.Text = string(v.Lines().Value(src))
			if lang := v.Language(src); language.Match(lang) {
				node.Language = string(lang)
			}
		case *ast.CodeBlock:
			node.Type = "code_block"
			node.Text = string(v.Lines().Value(src))
		case *ext.Table:
			node.Type = "table"
			d.Tables++
		case *ext.TableHeader:
			node.Type = "table_header"
		case *ext.TableRow:
			node.Type = "table_row"
		case *ext.TableCell:
			node.Type = "table_cell"
			node.Align = v.Alignment.String()
			inCell = true
		case *ast.RawHTML:
			if !inCell || !tableBreak.Match(v.Segments.Value(src)) {
				return nil
			}
			node.Type = "line_break"
			d.Breaks++
		case *ast.HTMLBlock, *ast.LinkReferenceDefinition:
			return nil
		case *ast.Link:
			dest := plain(v.Destination)
			if m := wikiLink.FindStringSubmatch(dest); m != nil {
				node.Type = "wiki_link"
				node.ShortCode = m[1]
				if len(m[2]) > maxEncodedFragment {
					return errors.New("invalid wiki fragment")
				}
				fragment, err := url.PathUnescape(m[2])
				if err != nil || !validFragment(fragment) {
					return errors.New("invalid wiki fragment")
				}
				node.Fragment = fragment
				d.Links = append(d.Links, link{m[1], fragment})
				if !codes[m[1]] {
					d.Codes = append(d.Codes, m[1])
					codes[m[1]] = true
				}
			} else if external(dest) {
				node.Type = "link"
				node.Href = dest
			} else {
				return fmt.Errorf("invalid wiki link at byte %d", v.Pos())
			}
		case *ast.AutoLink:
			node.Type = "link"
			node.Href = string(v.URL(src))
			node.Text = string(v.Label(src))
			if v.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(node.Href, "mailto:") {
				node.Href = "mailto:" + node.Href
			}
			if !external(node.Href) {
				return errors.New("invalid autolink")
			}
		case *ast.Image:
			m := wikiAsset.FindSubmatch(v.Destination)
			if m == nil {
				return errors.New("invalid wiki image")
			}
			node.Type = "image"
			node.AssetID = string(m[1])
			node.Alt = label(n, src)
			leaf = true
			if !assets[node.AssetID] {
				assets[node.AssetID] = true
				d.Assets = append(d.Assets, node.AssetID)
			}
			if len(d.Assets) > maxImages {
				return errLimit
			}
		default:
			return fmt.Errorf("unsupported wiki syntax: %s", n.Kind())
		}
		if err := push(node); err != nil {
			return err
		}
		if !leaf {
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if err := visit(c, node.Index, inCell); err != nil {
					return err
				}
			}
		}
		if br {
			if err := push(WikiNode{ParentIndex: parent, Type: "line_break"}); err != nil {
				return err
			}
		}
		if br || node.Type == "line_break" || n.Type() == ast.TypeBlock {
			projection.WriteByte('\n')
		}
		return nil
	}
	err = visit(root, -1, false)
	d.Text = strings.TrimSpace(projection.String())
	return d, err
}
