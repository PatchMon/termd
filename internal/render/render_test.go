package render

import (
	"strings"
	"testing"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/x/ansi"
)

func testRenderer() *Renderer {
	return New(theme.Dark())
}

func TestBuildSingleSection(t *testing.T) {
	doc, err := testRenderer().Build([]string{"# Hello\n\nWorld"}, nil, 80)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if doc.ANSI == "" {
		t.Fatal("ANSI output is empty")
	}
	if len(doc.SectionOffsets) != 1 {
		t.Fatalf("expected 1 offset, got %d", len(doc.SectionOffsets))
	}
	if doc.SectionOffsets[0] != 0 {
		t.Errorf("first offset should be 0, got %d", doc.SectionOffsets[0])
	}
}

func TestBuildMultipleSections(t *testing.T) {
	sections := []string{
		"# Introduction\n\nSome text.",
		"## Details\n\nMore text with **bold** and *italic*.",
		"## Code\n\n```go\nfmt.Println(\"hello\")\n```",
	}
	doc, err := testRenderer().Build(sections, nil, 80)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(doc.SectionOffsets) != 3 {
		t.Fatalf("expected 3 offsets, got %d", len(doc.SectionOffsets))
	}
	for i := 1; i < len(doc.SectionOffsets); i++ {
		if doc.SectionOffsets[i] <= doc.SectionOffsets[i-1] {
			t.Errorf("offset[%d]=%d should exceed offset[%d]=%d",
				i, doc.SectionOffsets[i], i-1, doc.SectionOffsets[i-1])
		}
	}
}

// Section offsets must land on the section's own first line, since they drive
// outline navigation.
func TestBuildOffsetsPointAtHeadings(t *testing.T) {
	sections := []string{
		"# First\n\nBody of first.",
		"## Second\n\nBody of second.",
		"## Third\n\nBody of third.",
	}
	doc, err := testRenderer().Build(sections, nil, 80)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	lines := strings.Split(doc.ANSI, "\n")
	for i, want := range []string{"First", "Second", "Third"} {
		off := doc.SectionOffsets[i]
		if off >= len(lines) {
			t.Fatalf("offset %d out of range", off)
		}
		if got := ansi.Strip(lines[off]); !strings.Contains(got, want) {
			t.Errorf("section %d starts at %q, want it to contain %q", i, got, want)
		}
	}
}

func TestBuildEmptySection(t *testing.T) {
	if _, err := testRenderer().Build([]string{""}, nil, 80); err != nil {
		t.Fatalf("Build: %v", err)
	}
}

func TestBuildNarrowWidth(t *testing.T) {
	doc, err := testRenderer().Build(
		[]string{"# Title\n\nThis is a fairly long sentence that should wrap at narrow widths."}, nil, 30)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if doc.ANSI == "" {
		t.Fatal("ANSI output is empty at width 30")
	}
}

// Nothing may exceed the pane width; the viewport does not wrap, so an
// over-wide line silently runs off the right edge of the screen.
func TestBuildNeverExceedsPaneWidth(t *testing.T) {
	src := strings.Join([]string{
		"# A Document",
		"",
		"Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod",
		"tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam.",
		"",
		"| Feature | Status | Notes |",
		"|---------|--------|-------|",
		"| Tables | Done | GFM table extension with a deliberately long note cell |",
		"",
		"```go",
		"func veryLongFunctionName(withParameters string, andMore int) (string, error) { return \"\", nil }",
		"```",
		"",
		"> [!WARNING]",
		"> A warning with enough text that it has to wrap somewhere sensible.",
		"",
		"- A list item that is also quite long and will need to wrap at some point",
		"",
		"---",
	}, "\n")

	for _, width := range []int{40, 60, 80, 100, 160} {
		sections := mdutil.SplitByHeadings(src)
		srcs := make([]string, len(sections))
		for i := range sections {
			srcs[i] = sections[i].Source
		}
		doc, err := testRenderer().Build(srcs, nil, width)
		if err != nil {
			t.Fatalf("width %d: %v", width, err)
		}
		for i, line := range strings.Split(doc.ANSI, "\n") {
			if got := ansi.StringWidth(line); got > width {
				t.Errorf("width %d: line %d is %d columns: %q",
					width, i, got, ansi.Strip(line))
			}
		}
	}
}

// Code block extents are recorded during assembly, so they must line up with
// the frame actually emitted.
func TestBuildRecordsCodeBlockExtents(t *testing.T) {
	sections := []string{
		"# Doc\n\nIntro.\n\n```go\npackage main\n\nfunc main() {}\n```\n\nAfter.",
		"## Second\n\n```bash\necho hi\n```",
	}
	doc, err := testRenderer().Build(sections, nil, 80)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(doc.CodeBlocks) != 2 {
		t.Fatalf("got %d code blocks, want 2", len(doc.CodeBlocks))
	}

	lines := strings.Split(doc.ANSI, "\n")
	for i, cb := range doc.CodeBlocks {
		if cb.Start < 0 || cb.End >= len(lines) || cb.End < cb.Start {
			t.Fatalf("block %d has bad extent %d..%d", i, cb.Start, cb.End)
		}
		if top := ansi.Strip(lines[cb.Start]); !strings.HasPrefix(strings.TrimSpace(top), "┌") {
			t.Errorf("block %d does not start at a frame top: %q", i, top)
		}
		if bot := ansi.Strip(lines[cb.End]); !strings.HasPrefix(strings.TrimSpace(bot), "└") {
			t.Errorf("block %d does not end at a frame bottom: %q", i, bot)
		}
	}

	if doc.CodeBlocks[0].Lang != "go" || doc.CodeBlocks[1].Lang != "bash" {
		t.Errorf("languages = %q, %q", doc.CodeBlocks[0].Lang, doc.CodeBlocks[1].Lang)
	}
	if !strings.Contains(doc.CodeBlocks[0].Content, "package main") {
		t.Errorf("content not preserved: %q", doc.CodeBlocks[0].Content)
	}
}

func TestBuildRendersFrontMatter(t *testing.T) {
	fm := &mdutil.FrontMatter{Pairs: [][2]string{{"title", "My Doc"}, {"author", "Ibrahim"}}}
	doc, err := testRenderer().Build([]string{"# Body"}, fm, 80)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	plain := ansi.Strip(doc.ANSI)
	for _, want := range []string{"title", "My Doc", "author", "Ibrahim"} {
		if !strings.Contains(plain, want) {
			t.Errorf("front matter missing %q", want)
		}
	}
	// Sections still have to be reachable past the metadata header.
	if doc.SectionOffsets[0] == 0 {
		t.Error("section offset should account for the front matter block")
	}
}

// Headings must not be underlined: an underlined heading is indistinguishable
// from a link in the same document.
func TestHeadingsAreNotUnderlined(t *testing.T) {
	doc, err := testRenderer().Build([]string{"## A Heading\n\nBody text."}, nil, 80)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, line := range strings.Split(doc.ANSI, "\n") {
		if strings.Contains(ansi.Strip(line), "A Heading") && strings.Contains(line, "\x1b[4m") {
			t.Errorf("heading carries an underline: %q", line)
		}
	}
}

// The horizontal rule used to be a fixed 45-character string regardless of
// pane width.
func TestHorizontalRuleSpansWidth(t *testing.T) {
	for _, width := range []int{40, 80, 120} {
		doc, err := testRenderer().Build([]string{"Above.\n\n---\n\nBelow."}, nil, width)
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		found := false
		for _, line := range strings.Split(doc.ANSI, "\n") {
			plain := strings.TrimSpace(ansi.Strip(line))
			if plain != "" && strings.Trim(plain, "─") == "" {
				found = true
				if got := len([]rune(plain)); got != width-docMargin*2 {
					t.Errorf("width %d: rule is %d columns, want %d", width, got, width-docMargin*2)
				}
			}
		}
		if !found {
			t.Errorf("width %d: no horizontal rule rendered", width)
		}
	}
}
