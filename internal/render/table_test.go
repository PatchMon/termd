package render

import (
	"strings"
	"testing"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/x/ansi"
)

func testTable() *mdutil.Table {
	blocks := mdutil.Segment(strings.Join([]string{
		"| Feature         | Status  | Notes                          |",
		"|-----------------|---------|--------------------------------|",
		"| Heading outline | Done    | ATX headings split into nav    |",
		"| Fenced code     | Done    | Syntax highlighting via Chroma |",
		"| Images          | Partial | Callout with path and alt      |",
	}, "\n"))
	if len(blocks) != 1 || blocks[0].Kind != mdutil.BlockTable {
		panic("fixture did not parse as a table")
	}
	return blocks[0].Table
}

// A table must size to its content, not inflate to fill the pane. This is the
// specific behaviour glamour gets wrong by always setting a table width.
func TestRenderTableSizesToContent(t *testing.T) {
	pal := theme.Dark()
	out := renderTable(testTable(), pal, newInliner(pal), 200)

	got := blockWidth(out)
	// Content needs roughly 20 + 9 + 32 columns plus padding and borders.
	if got > 80 {
		t.Errorf("table width %d in a 200-column pane; should size to content", got)
	}
	if got < 40 {
		t.Errorf("table width %d is implausibly narrow", got)
	}
}

func TestRenderTableFitsNarrowPane(t *testing.T) {
	pal := theme.Dark()
	const maxWidth = 50
	out := renderTable(testTable(), pal, newInliner(pal), maxWidth)

	if got := blockWidth(out); got > maxWidth {
		t.Errorf("table width %d exceeds pane width %d", got, maxWidth)
	}
}

func TestRenderTableDrawsFullBox(t *testing.T) {
	pal := theme.Dark()
	out := ansi.Strip(renderTable(testTable(), pal, newInliner(pal), 120))
	lines := strings.Split(out, "\n")

	first, last := lines[0], lines[len(lines)-1]
	if !strings.HasPrefix(first, "┌") || !strings.HasSuffix(first, "┐") {
		t.Errorf("top border = %q", first)
	}
	if !strings.HasPrefix(last, "└") || !strings.HasSuffix(last, "┘") {
		t.Errorf("bottom border = %q", last)
	}
	if !strings.Contains(out, "├") {
		t.Error("missing header divider")
	}
	// Body rows must not be separated by rules.
	if strings.Count(out, "├") != 1 {
		t.Errorf("expected exactly one header divider, got %d", strings.Count(out, "├"))
	}
}

func TestRenderTableRendersInlineMarkup(t *testing.T) {
	blocks := mdutil.Segment(strings.Join([]string{
		"| Item | Detail |",
		"|------|--------|",
		"| **b** | `code` |",
		"| :rocket: | [label](https://example.com) |",
	}, "\n"))
	pal := theme.Dark()
	out := renderTable(blocks[0].Table, pal, newInliner(pal), 120)
	plain := ansi.Strip(out)

	if strings.Contains(plain, "**") || strings.Contains(plain, "`") {
		t.Errorf("markup left unrendered: %q", plain)
	}
	if !strings.Contains(plain, "🚀") {
		t.Errorf("emoji shortcode not expanded: %q", plain)
	}
	if !strings.Contains(plain, "label") {
		t.Errorf("link label missing: %q", plain)
	}
}

func TestRenderTableAlignment(t *testing.T) {
	blocks := mdutil.Segment(strings.Join([]string{
		"| L | C | R |",
		"|:--|:-:|--:|",
		"| a | b | c |",
	}, "\n"))
	tbl := blocks[0].Table
	if tbl.Aligns[0] != mdutil.AlignLeft ||
		tbl.Aligns[1] != mdutil.AlignCenter ||
		tbl.Aligns[2] != mdutil.AlignRight {
		t.Fatalf("alignments = %v", tbl.Aligns)
	}
	pal := theme.Dark()
	if out := renderTable(tbl, pal, newInliner(pal), 120); out == "" {
		t.Error("empty render")
	}
}
