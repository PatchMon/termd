package ui

import (
	"strings"
	"testing"

	"github.com/PatchMon/termd/internal/render"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func newTestModel(md string, w, h int) *model {
	pal := theme.Dark()
	m := &model{
		path:         "/tmp/test.md",
		pal:          pal,
		rnd:          render.New(pal),
		sel:          0,
		sbarTop:      0,
		sidebarFocus: true,
		width:        w,
		height:       h,
		matchIdx:     -1,
	}
	m.searchInput = newSearchInput(pal)
	m.loadSource(md)
	m.vp = viewport.New(40, 10)
	m.vp.MouseWheelEnabled = true
	m.rebuildLayout()
	return m
}

const testMD = "# Hello\n\nSome body text here.\n\n## Second\n\nMore content paragraph."

func TestViewLayoutContentVisible(t *testing.T) {
	m := newTestModel(testMD, 120, 30)

	if m.doc == nil {
		t.Fatalf("doc is nil; err=%q", m.err)
	}
	if m.doc.ANSI == "" {
		t.Fatal("doc.ANSI is empty — nothing was rendered")
	}

	lines := strings.Split(m.View(), "\n")
	if len(lines) < m.height-2 || len(lines) > m.height+2 {
		t.Errorf("expected ~%d lines, got %d", m.height, len(lines))
	}

	hasContentRight := false
	for i, line := range lines {
		if i == 0 || i >= len(lines)-1 {
			continue
		}
		runes := []rune(line)
		if len(runes) > m.sidebarW+5 {
			if strings.TrimSpace(string(runes[m.sidebarW+2:])) != "" {
				hasContentRight = true
				break
			}
		}
	}
	if !hasContentRight {
		t.Error("no visible content in the right pane")
	}
}

func TestViewLayoutSidebarHeight(t *testing.T) {
	m := newTestModel("# A\n\nbody\n\n## B\n\nbody2\n\n## C\n\nbody3", 100, 24)
	if lines := strings.Split(m.View(), "\n"); len(lines) > m.height+2 {
		t.Errorf("view has %d lines but terminal height is %d", len(lines), m.height)
	}
}

func TestViewLayoutNarrowTerminal(t *testing.T) {
	for _, w := range []int{40, 50, 60} {
		m := newTestModel(testMD, w, 20)

		if m.sidebarW+m.contentW+2 > m.width {
			t.Errorf("width=%d: sidebar(%d) + scrollbars(2) + sep(1) + content(%d) = %d > %d",
				w, m.sidebarW, m.contentW, m.sidebarW+m.contentW+2, m.width)
		}
		if lines := strings.Split(m.View(), "\n"); len(lines) > 22 {
			t.Errorf("width=%d: view has %d lines for height 20", w, len(lines))
		}
		if m.doc == nil {
			t.Errorf("width=%d: doc is nil; err=%q", w, m.err)
		}
	}
}

func TestViewLayoutVeryNarrowTerminal(t *testing.T) {
	m := newTestModel(testMD, 30, 15)
	if m.sidebarW+m.contentW+2 > m.width {
		t.Errorf("sidebar(%d) + scrollbars(2) + sep(1) + content(%d) = %d > width(%d)",
			m.sidebarW, m.contentW, m.sidebarW+m.contentW+2, m.width)
	}
	if m.View() == "" {
		t.Error("View() is empty at 30 cols")
	}
}

// Every rendered row must be exactly the terminal width: a short row leaves the
// previous frame's pixels behind, a long one wraps and corrupts the layout.
func TestViewRowsAreExactlyTerminalWidth(t *testing.T) {
	for _, size := range []struct{ w, h int }{{80, 24}, {120, 30}, {60, 20}} {
		m := newTestModel(testMD, size.w, size.h)
		for i, line := range strings.Split(m.View(), "\n") {
			if got := ansi.StringWidth(line); got != size.w {
				t.Errorf("%dx%d: row %d is %d columns, want %d",
					size.w, size.h, i, got, size.w)
			}
		}
	}
}

// ── Search ───────────────────────────────────────────

func TestHighlightInLinePlainText(t *testing.T) {
	result := highlightInLine("Hello World Hello", "hello", dummyStyle())
	if count := strings.Count(strings.ToLower(ansi.Strip(result)), "hello"); count != 2 {
		t.Errorf("expected 2 occurrences preserved, got %d in %q", count, ansi.Strip(result))
	}
}

// Highlighting must not flatten the styling of the line it lands on. The old
// implementation rebuilt matched lines from stripped text, so searching turned
// every matching line monochrome.
func TestHighlightInLinePreservesSurroundingStyle(t *testing.T) {
	const red = "\x1b[38;2;255;0;0m"
	line := red + "keep this " + "\x1b[0m" + "\x1b[1mmatch\x1b[0m" + red + " and this\x1b[0m"

	got := highlightInLine(line, "match", dummyStyle())

	if ansi.Strip(got) != ansi.Strip(line) {
		t.Errorf("text changed: %q vs %q", ansi.Strip(got), ansi.Strip(line))
	}
	if !strings.Contains(got, red) {
		t.Error("surrounding colour was discarded")
	}
	if strings.Count(got, red) < strings.Count(line, red) {
		t.Errorf("lost colour runs: %d vs %d", strings.Count(got, red), strings.Count(line, red))
	}
}

func TestHighlightInLineHandlesOSCHyperlinks(t *testing.T) {
	line := "\x1b]8;;https://example.com\x1b\\click here\x1b]8;;\x1b\\ after"
	got := highlightInLine(line, "here", dummyStyle())

	if ansi.Strip(got) != ansi.Strip(line) {
		t.Errorf("text changed: %q vs %q", ansi.Strip(got), ansi.Strip(line))
	}
	if !strings.Contains(got, "https://example.com") {
		t.Error("hyperlink target was mangled")
	}
}

func TestSearchFindsMatches(t *testing.T) {
	m := newTestModel("# Title\n\nHello world.\n\n## Other\n\nGoodbye world.", 120, 30)

	m.searchQuery = "world"
	m.matchIdx = 0
	m.applyContent()

	if m.matchCount < 2 {
		t.Errorf("expected at least 2 match lines, got %d", m.matchCount)
	}
	if len(m.matchLines) != m.matchCount {
		t.Errorf("matchLines len %d != matchCount %d", len(m.matchLines), m.matchCount)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	m := newTestModel("# Title\n\nHELLO World hello", 120, 30)
	m.searchQuery = "hello"
	m.matchIdx = 0
	m.applyContent()
	if m.matchCount == 0 {
		t.Fatal("expected case-insensitive matches, got 0")
	}
}

func TestSearchNoMatch(t *testing.T) {
	m := newTestModel("# Title\n\nSome text", 120, 30)
	m.searchQuery = "zzzznotfound"
	m.matchIdx = 0
	m.applyContent()
	if m.matchCount != 0 {
		t.Errorf("expected 0 matches, got %d", m.matchCount)
	}
}

func TestSearchClearRestoresContent(t *testing.T) {
	m := newTestModel(testMD, 120, 30)
	original := m.doc.ANSI

	m.searchQuery = "body"
	m.matchIdx = 0
	m.applyContent()
	m.clearSearch()

	if m.doc.ANSI != original {
		t.Error("clearing search did not restore original content")
	}
}

func TestSearchHeaderShowsQuery(t *testing.T) {
	m := newTestModel(testMD, 120, 30)
	m.searchQuery = "hello"
	m.matchCount = 1
	m.matchIdx = 0

	if !strings.Contains(m.renderHeader(), "hello") {
		t.Error("header should show the query")
	}
}

func TestSyncSelectionFromScroll(t *testing.T) {
	filler := strings.Repeat("Line of text.\n\n", 20)
	md := "# First\n\n" + filler + "## Second\n\n" + filler + "## Third\n\n" + filler
	m := newTestModel(md, 100, 12)

	if m.doc == nil {
		t.Fatalf("doc is nil; err=%q", m.err)
	}
	if len(m.doc.SectionOffsets) != 3 {
		t.Fatalf("expected 3 section offsets, got %d", len(m.doc.SectionOffsets))
	}
	if m.sel != 0 {
		t.Errorf("initial sel: got %d, want 0", m.sel)
	}

	m.vp.SetYOffset(m.doc.SectionOffsets[1] + 1)
	m.syncSelectionFromScroll()
	if m.sel != 1 {
		t.Errorf("after scrolling to section 1: sel=%d, want 1", m.sel)
	}

	m.vp.SetYOffset(m.doc.SectionOffsets[2])
	m.syncSelectionFromScroll()
	if m.sel != 2 {
		t.Errorf("after scrolling to section 2: sel=%d, want 2", m.sel)
	}

	m.vp.SetYOffset(0)
	m.syncSelectionFromScroll()
	if m.sel != 0 {
		t.Errorf("after scrolling to top: sel=%d, want 0", m.sel)
	}
}

func TestCodeBlockExtentsRecorded(t *testing.T) {
	md := "# Hello\n\nSome intro text.\n\n```go\nfmt.Println(\"hello\")\n```\n\n" +
		"Middle text.\n\n```bash\necho world\n```\n"
	m := newTestModel(md, 100, 30)

	if len(m.doc.CodeBlocks) != 2 {
		t.Fatalf("expected 2 code blocks, got %d", len(m.doc.CodeBlocks))
	}
	if m.doc.CodeBlocks[1].Start <= m.doc.CodeBlocks[0].Start {
		t.Errorf("block 1 (%d) should start after block 0 (%d)",
			m.doc.CodeBlocks[1].Start, m.doc.CodeBlocks[0].Start)
	}
	for i, cb := range m.doc.CodeBlocks {
		if cb.End < cb.Start {
			t.Errorf("block %d has inverted extent %d..%d", i, cb.Start, cb.End)
		}
	}
}

func TestCodeBlockInView(t *testing.T) {
	filler := strings.Repeat("Line of text.\n\n", 15)
	md := "# Top\n\n" + filler + "```go\nfmt.Println(\"hello\")\n```\n\n" +
		filler + "```bash\necho world\n```\n\n" + filler
	m := newTestModel(md, 100, 12)

	if len(m.doc.CodeBlocks) != 2 {
		t.Fatalf("expected 2 code blocks, got %d", len(m.doc.CodeBlocks))
	}

	for want, cb := range m.doc.CodeBlocks {
		m.vp.SetYOffset(cb.Start)
		if got := m.codeBlockInView(); got != want {
			t.Errorf("at offset %d expected block %d in view, got %d", cb.Start, want, got)
		}
	}
}

// Scrolling far from any code block must report none rather than the nearest.
func TestCodeBlockInViewNoneWhenAway(t *testing.T) {
	filler := strings.Repeat("Line of text.\n\n", 40)
	md := "# Top\n\n```go\nx := 1\n```\n\n" + filler
	m := newTestModel(md, 100, 10)

	if len(m.doc.CodeBlocks) != 1 {
		t.Fatalf("expected 1 code block, got %d", len(m.doc.CodeBlocks))
	}
	m.vp.SetYOffset(m.doc.CodeBlocks[0].End + 60)
	if got := m.codeBlockInView(); got != -1 {
		t.Errorf("expected no block in view, got %d", got)
	}
}

func TestSidebarMarksSelection(t *testing.T) {
	m := newTestModel("# A\n\nbody\n\n## B\n\nbody2\n\n## C\n\nbody3", 100, 24)
	m.sel = 1

	lines := strings.Split(m.renderSidebar(m.innerHeight()), "\n")
	if len(lines) < 3 {
		t.Fatalf("sidebar has %d rows", len(lines))
	}
	if !strings.Contains(ansi.Strip(lines[1]), "▌") {
		t.Errorf("selected row lacks the accent marker: %q", ansi.Strip(lines[1]))
	}
	if strings.Contains(ansi.Strip(lines[0]), "▌") {
		t.Errorf("unselected row carries the marker: %q", ansi.Strip(lines[0]))
	}
}

func dummyStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true)
}
