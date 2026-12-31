package wiki

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
)

const testAsset = "01234567-1234-5678-abcd-0123456789ab"

func TestFlatMarkdown(t *testing.T) {
	body := "# 基础 知识\n## 基础 知识\n### 基础 知识\n#### Français 介绍\n##### العربية\n###### 日本語\n\n" +
		"|字段|说明|\n|:--|--:|\n|一<br>二<BR/>三<br />四|~~删除~~|\n\n" +
		"3. 前文 ![示例](wiki-asset://" + testAsset + ") 后文\n   - [x] 完成\n   - [ ] 未完成\n\n" +
		"> > **强调** *注意* [站内](wiki://1234567890#intro) [重复](wiki://1234567890#intro)\n\n" +
		"[站外](https://example.org/a) [邮件](mailto:test@example.org) [普通](http://example.org)\n\n" +
		"`[无效](wiki://3333333333)`\n\n```go\n![示例](wiki-asset://" + testAsset + ") [保护](wiki://3333333333)\n```\n\nhttps://example.org"
	d, err := render(body)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"基础-知识", "基础-知识-2", "基础-知识-3", "français-介绍", "العربية", "日本語"}
	if len(d.TOC) != 6 {
		t.Fatal(d.TOC)
	}
	for i, h := range d.TOC {
		if h.Level != i+1 || h.Anchor != expected[i] {
			t.Fatal(h)
		}
	}
	if len(d.Links) != 2 || d.Links[0].Fragment != "intro" || !slices.Equal(d.Codes, []string{"1234567890"}) || !slices.Equal(d.Assets, []string{testAsset}) {
		t.Fatal(d.Links, d.Codes, d.Assets)
	}
	kinds := map[string]int{}
	for i, n := range d.Nodes {
		kinds[n.Type]++
		if n.Index != i || (i == 0 && n.ParentIndex != -1) || (i > 0 && (n.ParentIndex < 0 || n.ParentIndex >= i)) {
			t.Fatal(n)
		}
		switch n.Type {
		case "image":
			prev, next := d.Nodes[i-1], d.Nodes[i+1]
			if n.Alt != "示例" || prev.ParentIndex != n.ParentIndex || next.ParentIndex != n.ParentIndex || !strings.Contains(prev.Text, "前文") || !strings.Contains(next.Text, "后文") {
				t.Fatal(prev, n, next)
			}
		case "list":
			if n.Ordered && n.Start != 3 {
				t.Fatal(n)
			}
		case "task":
			if n.Checked == nil || *n.Checked != (kinds["task"] == 1) {
				t.Fatal(n)
			}
		case "code_block":
			if n.Language != "go" || !strings.Contains(n.Text, "wiki://3333333333") {
				t.Fatal(n)
			}
		case "table_cell":
			if n.Align != "left" && n.Align != "right" {
				t.Fatal(n)
			}
		}
	}
	for k, count := range map[string]int{"task": 2, "table": 1, "table_cell": 4, "line_break": 3, "strikethrough": 1, "blockquote": 2, "strong": 1, "emphasis": 1, "code": 1, "code_block": 1, "link": 3, "image": 1, "wiki_link": 2} {
		if kinds[k] != count {
			t.Errorf("%s: got %d want %d", k, kinds[k], count)
		}
	}
	if d.Tables != 1 || d.Breaks != 3 || !strings.Contains(d.Text, "一\n二\n三\n四") {
		t.Fatal(d.Text)
	}
}
func TestMarkdownPolicyAndLimits(t *testing.T) {
	d, err := render("<script>alert(2)</script>\n\n正文 <b onclick='bad()'>安全</b> <br> <img src=x onerror=bad()>\n\n" + strings.Repeat("字", 17000) + "结尾")
	if err != nil || strings.ContainsAny(d.Text, "<>") || strings.Contains(d.Text, "bad()") || !strings.HasSuffix(d.Text, "结尾") {
		t.Fatal("unsafe or truncated projection", err)
	}
	for _, url := range []string{"javascript:alert(1)", "data:text/html,bad", "vbscript:bad", "//example.org", "http:bad", "wiki://0123456789", "wiki://1234567890/other"} {
		if _, err := render("[x](" + url + ")"); err == nil {
			t.Errorf("accepted %s", url)
		}
	}
	var many strings.Builder
	for i := 0; i < 41; i++ {
		fmt.Fprintf(&many, "![](wiki-asset://00000000-0000-0000-0000-%012d)\n", i)
	}
	for _, src := range []string{many.String(), "![](https://example.org/a.png)", "![](wiki-asset://" + strings.ToUpper(testAsset) + ")", strings.Repeat("> ", maxDepth) + "x", strings.Repeat("*x* ", maxNodes), strings.Repeat("a", maxMarkdown+1)} {
		if _, err := render(src); err == nil {
			t.Errorf("accepted invalid source (%d bytes)", len(src))
		}
	}
}
func TestSourceRewrite(t *testing.T) {
	const code = "`[代码](./a.md)`\n\n```\n[代码](./a.md)\n```"
	page := app.WikiImportPage{SourceKey: "a", SourcePath: "docs/a.md", SectionSlug: "s", Title: "标题", Summary: "摘要", Markdown: "[链接](./a.md#top) [引用][ref]\n\n[ref]: ./a.md\n\n" + code}
	in := app.WikiSnapshotInput{SchoolSlug: "east", Reason: "test", Sections: []app.WikiImportSection{{Slug: "s", Names: map[string]string{"zh-CN": "测试"}}}, Pages: []app.WikiImportPage{page}}
	s, err := prepare(in)
	if err != nil {
		t.Fatal(err)
	}
	s.pages["a"].code = "1234567890"
	body, doc, err := s.pages["a"].rewrite(s, nil)
	if err != nil || !strings.HasSuffix(body, code) || len(doc.Links) != 2 || !strings.Contains(body, "wiki://1234567890#top") {
		t.Fatal(body, err)
	}
	for _, url := range []string{"../../a.md", "%2e%2e/%2e%2e/a.md", "/a.md", "javascript:alert(1)", "missing.md", "data:text/html,X", "//example.org"} {
		in.Pages[0].Markdown = "[x](" + url + ")"
		if _, err := prepare(in); err == nil {
			t.Errorf("accepted %q", url)
		}
	}
	in.Pages[0] = page
	for _, parent := range []string{"absent", "a"} {
		in.Pages[0].ParentSourceKey = parent
		if _, err := prepare(in); err == nil {
			t.Fatal(parent)
		}
	}
	in.Pages[0] = page
	for i := range 6 {
		v := page
		v.SourceKey = fmt.Sprint(i)
		v.SourcePath = v.SourceKey + ".md"
		v.ParentSourceKey = in.Pages[i].SourceKey
		in.Pages = append(in.Pages, v)
	}
	if _, err := prepare(in); err == nil {
		t.Fatal("accepted seven levels")
	}
}

func TestWikiLineStats(t *testing.T) {
	for _, tc := range []struct {
		before, after  string
		added, removed int32
	}{
		{"", "one\ntwo", 2, 0},
		{"first\r\nsecond\r", "first\nsecond\n", 0, 0},
		{"first\nnext\nlast", "first\nlast", 0, 1},
		{"one\ntwo", "one\nthree\nfour", 2, 1},
	} {
		a, d := lineStats(tc.before, tc.after)
		if a == nil || d == nil || *a != tc.added || *d != tc.removed {
			t.Errorf("incorrect stats for %+v", tc)
		}
	}
	if a, d := lineStats(strings.Repeat("x\n", 10001), ""); a != nil || d != nil {
		t.Fatal("budget overflow must have null stats")
	}
}

func TestLongHeadingAnchors(t *testing.T) {
	ids := anchors{}
	long := strings.Repeat("中", 22000)
	base := strings.Repeat("中", 85)
	if ids.unique(long) != base || ids.unique(long+"文") != base+"-2" {
		t.Fatal("truncate on a UTF-8 boundary before resolving collisions")
	}
	if ids.unique(base+" more") != base+"-3" || ids.unique(strings.Repeat("-", 257)) != "section" {
		t.Fatal("truncated separators must not trail the anchor")
	}
}

func TestHeadingLinksRoundTrip(t *testing.T) {
	for _, title := range []string{strings.Repeat("a", 240), strings.Repeat("a", 241), strings.Repeat("中", 27)} {
		anchors := anchors{}
		for range 2 {
			anchor := anchors.unique(title)
			p := &sourcePage{WikiImportPage: app.WikiImportPage{SourcePath: "test.md", SourceKey: "test"}}
			link, err := p.resolve("#"+anchor, false, &snapshot{})
			if err != nil {
				t.Fatal(anchor, err)
			}
			d, err := render("[text](wiki://1234567890" + link.fragment + ")")
			if err != nil || len(d.Links) != 1 || d.Links[0].Fragment != anchor {
				t.Fatal(anchor, err)
			}
		}
	}
	if _, err := render("[text](wiki://1234567890#" + strings.Repeat("a", 241) + ")"); err == nil {
		t.Fatal("accepted an oversized decoded anchor")
	}
}
