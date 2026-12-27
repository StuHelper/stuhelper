package wiki

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type wikiGoldenIndex struct {
	Depth    int
	Blocks   [][5]int
	Headings [][]any
}

// Independent test oracle over the actual projection shape. The backend does
// not use the client ABI in production.
func projectionIndex(nodes []WikiNode, kinds []string) (wikiGoldenIndex, int) {
	result := wikiGoldenIndex{Blocks: [][5]int{}, Headings: [][]any{}}
	if len(nodes) > maxNodes {
		return result, 3
	}
	path := []int{0}
	rows, cols, cells := map[int]int{}, map[int]int{}, map[int]int{}
	for i, n := range nodes[1:] {
		d := slices.Index(path, n.ParentIndex) + 1
		if d == 0 || n.Type == "document" || n.Index != i+1 {
			return result, 5
		}
		if d > maxDepth {
			return result, 3
		}
		result.Depth = max(result.Depth, d)
		path = append(path[:d], n.Index)
		p := nodes[n.ParentIndex]
		if p.Type == "table_row" || p.Type == "table_header" {
			if n.Type != "table_cell" {
				return result, 5
			}
			cells[p.Index]++
			cols[p.ParentIndex] = max(cols[p.ParentIndex], cells[p.Index])
		}
		if p.Type == "table" && (n.Type == "table_row" || n.Type == "table_header") {
			rows[p.Index]++
		}
		if d == 1 {
			result.Blocks = append(result.Blocks, [5]int{n.Index, 0, slices.Index(kinds, n.Type), n.Level, 0})
		}
		b := len(result.Blocks) - 1
		result.Blocks[b][1] = n.Index + 1
		if n.Type == "heading" && n.Anchor != "" {
			result.Headings = append(result.Headings, []any{float64(n.Index), float64(b), float64(n.Level), n.Anchor})
		}
	}
	for table, count := range rows {
		if count*cols[table] > maxNodes {
			return result, 3
		}
	}
	return result, 0
}

func TestSharedWikiAndSHA256Vectors(t *testing.T) {
	data, err := os.ReadFile("../../../../crates/stuhelper-core-rs/tests/wiki_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Kinds []string
		Wiki  []struct {
			Name, Markdown  string
			GoQuotes, Error int
			GoReject        bool
			Runs            []struct {
				Kind, Parent, Count, Step, Level int
				Anchor                           string
			}
			Expected wikiGoldenIndex
		}
		SHA256 []struct {
			Chunks []string
			Hex    string
		}
	}
	if err = json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Wiki) == 0 || len(vectors.SHA256) == 0 {
		t.Fatal("missing vectors")
	}
	for _, v := range vectors.Wiki {
		t.Run(v.Name, func(t *testing.T) {
			nodes := []WikiNode{{Type: "document", ParentIndex: -1}}
			for _, r := range v.Runs {
				for i := range max(1, r.Count) {
					nodes = append(nodes, WikiNode{Index: len(nodes), Type: vectors.Kinds[r.Kind], ParentIndex: r.Parent + i*r.Step, Anchor: r.Anchor, Level: r.Level})
				}
			}
			if v.GoQuotes > 0 {
				v.Markdown = strings.Repeat("> ", v.GoQuotes) + "x"
			}
			if v.Markdown != "" {
				doc, err := render(v.Markdown)
				if v.GoReject {
					if err != errLimit {
						t.Fatalf("expected parser depth rejection, got %v", err)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					for i := range doc.Nodes {
						doc.Nodes[i].Text = ""
					}
					if !reflect.DeepEqual(doc.Nodes, nodes) {
						t.Fatalf("Go projection mismatch: %+v", doc.Nodes)
					}
					nodes = doc.Nodes
				}
			}
			got, code := projectionIndex(nodes, vectors.Kinds)
			if code != v.Error || code == 0 && !reflect.DeepEqual(got, v.Expected) {
				t.Fatalf("index %+v (error %d), want %+v (error %d)", got, code, v.Expected, v.Error)
			}
		})
	}
	for _, v := range vectors.SHA256 {
		h := sha256.New()
		for _, chunk := range v.Chunks {
			h.Write([]byte(chunk))
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != v.Hex || fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(v.Chunks, "")))) != v.Hex {
			t.Fatal("SHA-256 mismatch")
		}
	}
	// A rule is one Markdown node and one projected node, plus the root.
	if doc, err := render(strings.Repeat("---\n\n", maxNodes-1)); err != nil || len(doc.Nodes) != maxNodes {
		t.Fatalf("node limit: %d %v", len(doc.Nodes), err)
	}
	if _, err := render(strings.Repeat("---\n\n", maxNodes)); err != errLimit {
		t.Fatalf("expected node limit, got %v", err)
	}
}
