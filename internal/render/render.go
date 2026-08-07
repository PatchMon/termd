package render

import (
	"fmt"
	"os"
	"strings"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/termimg"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// CodeBlockRef locates a rendered code block in the output.
//
// Line extents are recorded during assembly rather than recovered afterwards.
// The previous approach matched a block's first source line against the
// stripped ANSI output, which silently failed whenever highlighting altered
// the text and gave no way to tell a miss from a block at line zero.
type CodeBlockRef struct {
	Lang    string
	Content string
	Start   int // first line of the frame, inclusive
	End     int // last line of the frame, inclusive
}

// ImageRef locates a rendered image and records what it points at, so the TUI
// can open the underlying file and manage anchored placements.
type ImageRef struct {
	Alt    string
	Target string // absolute path, or URL for remote images
	Line   int    // first line of the image block
	Rows   int    // lines the block occupies

	// Anchored marks an image drawn at the cursor rather than into text
	// cells. iTerm2 and sixel bitmaps cannot be clipped, so the viewport has
	// to suppress them unless the whole block is on screen.
	Anchored bool
}

// Document is a rendered markdown file plus the offsets needed to navigate it.
type Document struct {
	ANSI           string
	SectionOffsets []int
	CodeBlocks     []CodeBlockRef
	Images         []ImageRef
}

// Renderer turns markdown sections into ANSI. It holds the palette and colour
// profile so they are resolved once rather than per render, and caches the
// glamour renderer across rebuilds at the same width.
type Renderer struct {
	pal   theme.Palette
	prof  termenv.Profile
	proto termimg.Protocol
	in    *inliner

	glam      *glamour.TermRenderer
	glamWidth int

	// baseDir resolves relative image paths against the document's location.
	baseDir string
}

// SetBaseDir sets the directory relative image paths are resolved against.
func (r *Renderer) SetBaseDir(dir string) { r.baseDir = dir }

// New returns a Renderer for pal, detecting the terminal's colour profile.
func New(pal theme.Palette) *Renderer {
	out := termenv.NewOutput(os.Stdout)
	return &Renderer{
		pal:   pal,
		prof:  out.ColorProfile(),
		proto: termimg.Detect(),
		in:    newInliner(pal),
	}
}

// Palette exposes the renderer's palette so the TUI chrome can match it.
func (r *Renderer) Palette() theme.Palette { return r.pal }

// Protocol reports the terminal graphics protocol in use, if any.
func (r *Renderer) Protocol() termimg.Protocol { return r.proto }

// SetProtocol overrides the detected graphics protocol. Tests use it to
// exercise each encoder without depending on the terminal running them.
func (r *Renderer) SetProtocol(p termimg.Protocol) { r.proto = p }

// glamourFor returns a glamour renderer configured for the given width,
// rebuilding only when the width actually changes.
func (r *Renderer) glamourFor(width int) (*glamour.TermRenderer, error) {
	if r.glam != nil && r.glamWidth == width {
		return r.glam, nil
	}
	g, err := glamour.NewTermRenderer(
		glamour.WithColorProfile(r.prof),
		glamour.WithStyles(customStyle(r.pal, width)),
		glamour.WithWordWrap(width),
		glamour.WithEmoji(),
	)
	if err != nil {
		return nil, fmt.Errorf("glamour: %w", err)
	}
	r.glam, r.glamWidth = g, width
	return g, nil
}

// Build renders sections at the given pane width.
//
// Rather than handing whole sections to glamour, each is segmented so that
// tables, fenced code and alerts can be rendered directly; glamour keeps the
// prose. Spacing is applied here, one blank line between blocks and between
// sections, instead of compounding a join with glamour's own block padding.
func (r *Renderer) Build(sections []string, fm *mdutil.FrontMatter, paneWidth int) (*Document, error) {
	if paneWidth < 24 {
		paneWidth = 24
	}
	contentW := paneWidth - docMargin*2
	if contentW < 12 {
		contentW = 12
	}

	g, err := r.glamourFor(paneWidth)
	if err != nil {
		return nil, err
	}

	var lines []string
	var codeBlocks []CodeBlockRef
	var images []ImageRef
	offsets := make([]int, len(sections))

	if fm != nil && len(fm.Pairs) > 0 {
		lines = append(lines, r.frontMatterLines(fm, contentW)...)
		lines = append(lines, "")
	}

	for i, src := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		offsets[i] = len(lines)

		blocks := mdutil.Segment(strings.TrimSpace(src))
		if len(blocks) == 0 {
			lines = append(lines, "")
			continue
		}

		for j, blk := range blocks {
			if j > 0 {
				lines = append(lines, "")
			}
			switch blk.Kind {
			case mdutil.BlockCode:
				start := len(lines)
				frame := renderCode(blk.Text, blk.Lang, r.pal, r.prof, contentW)
				lines = append(lines, indentLines(frame)...)
				codeBlocks = append(codeBlocks, CodeBlockRef{
					Lang:    blk.Lang,
					Content: blk.Text,
					Start:   start,
					End:     len(lines) - 1,
				})

			case mdutil.BlockTable:
				tbl := renderTable(blk.Table, r.pal, r.in, contentW)
				lines = append(lines, indentLines(tbl)...)

			case mdutil.BlockAlert:
				al := renderAlert(blk.Alert, r.pal, r.in, contentW)
				lines = append(lines, indentLines(al)...)

			case mdutil.BlockImage:
				ref := ImageRef{
					Alt:    blk.Image.Alt,
					Target: blk.Image.Resolve(r.baseDir),
					Line:   len(lines),
					Rows:   1,
				}
				// The identifier is the image's position in the document, not
				// a running counter. Every rebuild — and a resize causes one —
				// then reuses the same IDs and replaces the images it already
				// sent, instead of leaving a copy of each behind in the
				// terminal's memory.
				id := len(images) + 1
				if rows, n, ok := renderInlineImage(blk.Image, r.proto, r.baseDir, contentW, id); ok {
					ref.Rows = n
					ref.Anchored = r.proto.Anchored()
					lines = append(lines, indentLines(strings.Join(rows, "\n"))...)
				} else {
					im := renderImage(blk.Image, r.pal, r.in, r.baseDir, contentW)
					lines = append(lines, indentLines(im)...)
				}
				images = append(images, ref)

			case mdutil.BlockMarkdown:
				out, err := g.Render(blk.Text)
				if err != nil {
					return nil, fmt.Errorf("render section %d: %w", i, err)
				}
				lines = append(lines, strings.Split(trimBlankEdges(out), "\n")...)
			}
		}
	}

	return &Document{
		ANSI:           strings.Join(lines, "\n"),
		SectionOffsets: offsets,
		CodeBlocks:     codeBlocks,
		Images:         images,
	}, nil
}

// frontMatterLines renders YAML front matter as a compact metadata header.
func (r *Renderer) frontMatterLines(fm *mdutil.FrontMatter, width int) []string {
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(r.pal.Muted))
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(r.pal.Text))

	keyW := 0
	for _, p := range fm.Pairs {
		if len(p[0]) > keyW {
			keyW = len(p[0])
		}
	}

	out := make([]string, 0, len(fm.Pairs)+1)
	for _, p := range fm.Pairs {
		key := keyStyle.Render(p[0] + strings.Repeat(" ", keyW-len(p[0])))
		out = append(out, strings.Repeat(" ", docMargin)+key+"  "+valStyle.Render(p[1]))
	}
	out = append(out, strings.Repeat(" ", docMargin)+
		lipgloss.NewStyle().Foreground(lipgloss.Color(r.pal.Rule)).
			Render(strings.Repeat("─", width)))
	return out
}

// indentLines splits a rendered block into lines and indents each to the
// document margin, leaving blank lines empty so they carry no trailing
// whitespace.
func indentLines(s string) []string {
	pad := strings.Repeat(" ", docMargin)
	raw := strings.Split(s, "\n")
	out := make([]string, len(raw))
	for i, l := range raw {
		if l == "" {
			out[i] = ""
			continue
		}
		out[i] = pad + l
	}
	return out
}

// trimBlankEdges removes leading and trailing blank lines from a rendered
// block, since inter-block spacing is applied by the assembler.
func trimBlankEdges(s string) string {
	lines := strings.Split(s, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	if start >= end {
		return ""
	}
	return strings.Join(lines[start:end], "\n")
}
