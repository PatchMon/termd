package mdutil

import (
	"strings"
	"testing"
)

func TestSegmentSplitsKinds(t *testing.T) {
	src := strings.Join([]string{
		"Intro paragraph.",
		"",
		"| Feature | Status |",
		"|---------|:------:|",
		"| Tables  | Done   |",
		"| Code    | Done   |",
		"",
		"Between.",
		"",
		"```go",
		"func main() {}",
		"```",
		"",
		"> [!WARNING]",
		"> Careful here.",
		"",
		"Trailing.",
	}, "\n")

	blocks := Segment(src)

	var kinds []BlockKind
	for _, b := range blocks {
		kinds = append(kinds, b.Kind)
	}
	want := []BlockKind{
		BlockMarkdown, BlockTable, BlockMarkdown,
		BlockCode, BlockAlert, BlockMarkdown,
	}
	if len(kinds) != len(want) {
		t.Fatalf("got %d blocks %v, want %d %v", len(kinds), kinds, len(want), want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("block %d: got kind %d, want %d", i, kinds[i], want[i])
		}
	}

	tbl := blocks[1].Table
	if got := tbl.Headers; len(got) != 2 || got[0] != "Feature" || got[1] != "Status" {
		t.Errorf("headers = %q", got)
	}
	if len(tbl.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(tbl.Rows))
	}
	if tbl.Aligns[1] != AlignCenter {
		t.Errorf("column 1 align = %d, want AlignCenter", tbl.Aligns[1])
	}

	if blocks[3].Lang != "go" || strings.TrimSpace(blocks[3].Text) != "func main() {}" {
		t.Errorf("code block = %q lang %q", blocks[3].Text, blocks[3].Lang)
	}

	if blocks[4].Alert.Kind != "WARNING" || !strings.Contains(blocks[4].Alert.Body, "Careful") {
		t.Errorf("alert = %+v", blocks[4].Alert)
	}
}

// A fence must shield its contents: pipes and alert markers inside code are
// literal text, not table rows or callouts.
func TestSegmentIgnoresSyntaxInsideFence(t *testing.T) {
	src := strings.Join([]string{
		"```",
		"| not | a table |",
		"|-----|---------|",
		"> [!NOTE]",
		"```",
	}, "\n")

	blocks := Segment(src)
	if len(blocks) != 1 || blocks[0].Kind != BlockCode {
		t.Fatalf("got %d blocks, first kind %v; want 1 code block", len(blocks), blocks[0].Kind)
	}
	if !strings.Contains(blocks[0].Text, "| not | a table |") {
		t.Errorf("fence body lost content: %q", blocks[0].Text)
	}
}

func TestSegmentRejectsNonTables(t *testing.T) {
	// A pipe in prose without a delimiter row is not a table.
	blocks := Segment("Use a | b to pipe.\nMore prose.")
	if len(blocks) != 1 || blocks[0].Kind != BlockMarkdown {
		t.Fatalf("got %d blocks, kind %v; want single markdown block", len(blocks), blocks[0].Kind)
	}
}

func TestSegmentUnknownAlertStaysBlockquote(t *testing.T) {
	blocks := Segment("> [!SOMETHING]\n> body")
	if len(blocks) != 1 || blocks[0].Kind != BlockMarkdown {
		t.Fatalf("got %d blocks, kind %v; want markdown", len(blocks), blocks[0].Kind)
	}
}

func TestSplitRowHandlesEscapedPipes(t *testing.T) {
	got := splitRow(`| a \| b | c |`)
	want := []string{`a | b`, "c"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cell %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSplitFrontMatter(t *testing.T) {
	fm, body := SplitFrontMatter("---\ntitle: My Doc\nauthor: \"Ibrahim\"\nnested:\n  key: skipped\n---\n# Heading\n")
	if fm == nil {
		t.Fatal("expected front matter")
	}
	if len(fm.Pairs) != 2 {
		t.Fatalf("got pairs %v, want 2 scalars", fm.Pairs)
	}
	if fm.Pairs[0] != [2]string{"title", "My Doc"} {
		t.Errorf("pair 0 = %v", fm.Pairs[0])
	}
	if fm.Pairs[1] != [2]string{"author", "Ibrahim"} {
		t.Errorf("pair 1 = %v", fm.Pairs[1])
	}
	if !strings.HasPrefix(body, "# Heading") {
		t.Errorf("body = %q", body)
	}
}

func TestSplitFrontMatterAbsent(t *testing.T) {
	src := "# Just a doc\n\n---\n\nWith a rule.\n"
	fm, body := SplitFrontMatter(src)
	if fm != nil {
		t.Errorf("unexpected front matter %v", fm.Pairs)
	}
	if body != src {
		t.Errorf("body was modified")
	}
}
