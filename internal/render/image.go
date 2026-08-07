package render

import (
	"strings"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/termimg"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// maxImageRows caps how much vertical space one image may take, so a tall
// image cannot push the surrounding prose off the screen entirely.
const maxImageRows = 20

// renderInlineImage draws the image with a terminal graphics protocol.
//
// It returns the rendered rows and true on success. Every failure path —
// unsupported protocol, remote URL, missing file, undecodable format, a pane
// too small to be worth it — returns false so the caller falls back to the
// text callout. An image that cannot be drawn should still be announced.
func renderInlineImage(img *mdutil.Image, proto termimg.Protocol, baseDir string, width, id int) ([]string, int, bool) {
	if proto == termimg.ProtoNone || img == nil || img.Remote {
		return nil, 0, false
	}
	maxCols := min(width, termimg.MaxCells)
	maxRows := min(maxImageRows, termimg.MaxCells)
	if maxCols < 4 {
		return nil, 0, false
	}

	cellW, cellH := termimg.CellSize()
	loaded, err := termimg.Load(img.Resolve(baseDir), maxCols, maxRows, cellW, cellH)
	if err != nil {
		return nil, 0, false
	}
	rows, err := loaded.Encode(proto, id)
	if err != nil {
		return nil, 0, false
	}
	return rows, loaded.Rows, true
}

// renderImage draws a standalone image as a single-line callout.
//
// Terminals cannot paint bitmaps as ordinary text, so an image has to be
// announced rather than shown. Announcing it in one line matters: the previous
// five-line blockquote meant two images cost fourteen rows of a document the
// reader is trying to scan. The path is emitted as an OSC 8 hyperlink where
// the terminal supports it, so it can be opened with a click; `o` opens it
// from the keyboard everywhere else.
func renderImage(img *mdutil.Image, pal theme.Palette, in *inliner, baseDir string, width int) string {
	if img == nil {
		return ""
	}

	icon := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Muted)).Render("🖼")
	altStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Text))
	pathStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.LinkURL))

	alt := img.Alt
	if alt == "" {
		alt = "untitled image"
	}

	target := img.Resolve(baseDir)
	shown := target
	if !img.Remote {
		// The absolute path is what `o` will open, but the document's own
		// spelling is what the reader recognises.
		shown = img.Dest
	}

	line := icon + " " + in.render(alt, altStyle)
	sep := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Faint)).Render("  ·  ")

	// Drop the path rather than overflow when the pane is tight; the alt text
	// is the part that carries meaning.
	if avail := width - ansi.StringWidth(line) - 5; avail > 8 {
		if ansi.StringWidth(shown) > avail {
			shown = "…" + string([]rune(shown)[len([]rune(shown))-avail+1:])
		}
		rendered := pathStyle.Render(shown)
		if in.hyperlinks {
			rendered = osc8(fileURL(target, img.Remote), rendered)
		}
		line += sep + rendered
	}
	return line
}

// fileURL turns a local path into a file:// URL so OSC 8 can address it.
func fileURL(target string, remote bool) string {
	if remote {
		return target
	}
	if !strings.HasPrefix(target, "/") {
		return target
	}
	return "file://" + target
}
