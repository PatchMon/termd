package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/PatchMon/termd/internal/mdutil"

	"github.com/charmbracelet/x/ansi"
)

func splitAtDisplayWidth(s string, cut int) (left, right string) {
	w := ansi.StringWidthWc(s)
	if cut >= w {
		return s, ""
	}
	return ansi.CutWc(s, 0, cut), ansi.CutWc(s, cut, w)
}

func hasGraphicNonSpace(s string) bool {
	for _, r := range ansi.Strip(s) {
		if !unicode.IsSpace(r) && unicode.IsGraphic(r) {
			return true
		}
	}
	return false
}

// expectedSidebarPlainLabel mirrors the label renderSidebar builds before
// styling, so the test fails if the two drift apart.
func expectedSidebarPlainLabel(sec mdutil.Section, sideTextW int, selected bool) string {
	indent := 0
	if sec.Level > 1 {
		indent = min(3, sec.Level-1) * 2
	}
	label := sec.Title
	avail := sideTextW - 2 - indent
	if avail < 4 {
		avail = 4
	}
	if r := []rune(label); len(r) > avail {
		label = string(r[:avail-1]) + "…"
	}
	marker := " "
	if selected {
		marker = "▌"
	}
	return marker + " " + strings.Repeat(" ", indent) + label
}

// testDocPath locates the fixture exercising every markdown feature termd
// renders. It lives under testdata/ so the go tool ignores it and it stays out
// of the repository root.
func testDocPath(t *testing.T) string {
	t.Helper()
	return filepath.Join("testdata", "sample.md")
}

// TestViewVerify renders the whole fixture end to end and checks the composed
// frame, rather than any single renderer, holds together.
func TestViewVerify(t *testing.T) {
	abs := testDocPath(t)
	data, err := os.ReadFile(abs) //nolint:gosec // G304: test fixture path
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	m := newTestModel(string(data), 120, 40)
	m.path = abs
	m.loadSource(string(data))
	m.rebuildLayout()

	if m.doc == nil {
		t.Fatalf("doc is nil after rebuildLayout; err=%q", m.err)
	}

	lines := strings.Split(m.View(), "\n")
	if len(lines) != m.height {
		t.Fatalf("View() line count: got %d, want %d", len(lines), m.height)
	}

	innerH := m.innerHeight()
	if innerH != m.height-2 {
		t.Fatalf("innerHeight: got %d, want %d", innerH, m.height-2)
	}

	// Both panes must carry visible content on every middle row.
	const halfW = 60
	for j := 0; j < innerH; j++ {
		left, right := splitAtDisplayWidth(lines[1+j], halfW)
		if !hasGraphicNonSpace(left) {
			t.Errorf("middle row %d: left half has no visible content", j+1)
		}
		if !hasGraphicNonSpace(right) {
			t.Errorf("middle row %d: right half has no visible content", j+1)
		}
	}

	// Sidebar labels must match what the outline says they are.
	for i := 0; i < len(m.sections) && i < innerH; i++ {
		sidePart, _ := splitAtDisplayWidth(lines[1+i], m.sidebarW)
		sideText := ansi.Strip(sidePart)
		want := expectedSidebarPlainLabel(m.sections[i], m.sidebarW-1, i == m.sel)
		if !strings.Contains(sideText, want) {
			t.Errorf("sidebar row %d: %q should contain %q", i, sideText, want)
		}
	}
}

// The document pane must render every feature the fixture exercises.
func TestViewVerifyRendersAllFeatures(t *testing.T) {
	abs := testDocPath(t)
	data, err := os.ReadFile(abs) //nolint:gosec // G304: test fixture path
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	m := newTestModel(string(data), 140, 40)
	m.path = abs
	m.loadSource(string(data))
	m.rebuildLayout()

	plain := ansi.Strip(m.doc.ANSI)

	checks := []struct{ name, want string }{
		{"table box corner", "┌"},
		{"table header divider", "├"},
		{"code frame language label", " go "},
		{"task list ticked", "✓"},
		{"task list unticked", "○"},
		{"bullet", "•"},
		{"blockquote bar", "┃"},
		{"emoji expansion", "🚀"},
	}
	for _, c := range checks {
		if !strings.Contains(plain, c.want) {
			t.Errorf("%s: %q not found in rendered output", c.name, c.want)
		}
	}

	// Raw markdown must not survive into the output.
	for _, leak := range []string{"```", "|---", "[!"} {
		if strings.Contains(plain, leak) {
			t.Errorf("raw markdown %q leaked into rendered output", leak)
		}
	}
}
