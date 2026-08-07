package render

import (
	"strings"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/charmbracelet/x/ansi"
)

// renderTable draws a GFM table with full box borders.
//
// glamour is not used here because it always calls table.Width(blockWidth),
// which inflates every table to fill the pane: a three-column table in a wide
// terminal ends up with 70 columns of whitespace around 15 characters of text.
// Leaving lipgloss's width unset lets it size to content, and we only impose a
// width when the natural size would overflow the pane.
func renderTable(tbl *mdutil.Table, pal theme.Palette, in *inliner, maxWidth int) string {
	if tbl == nil || len(tbl.Headers) == 0 {
		return ""
	}

	build := func(width int) string {
		t := table.New().
			Border(lipgloss.NormalBorder()).
			BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color(pal.TableBrd))).
			BorderTop(true).BorderBottom(true).
			BorderLeft(true).BorderRight(true).
			BorderColumn(true).BorderRow(false).
			BorderHeader(true).
			Wrap(true).
			StyleFunc(func(row, col int) lipgloss.Style {
				st := lipgloss.NewStyle().Padding(0, 1)
				if col >= 0 && col < len(tbl.Aligns) {
					switch tbl.Aligns[col] {
					case mdutil.AlignCenter:
						st = st.Align(lipgloss.Center)
					case mdutil.AlignRight:
						st = st.Align(lipgloss.Right)
					case mdutil.AlignLeft, mdutil.AlignDefault:
						st = st.Align(lipgloss.Left)
					}
				}
				return st
			})

		if width > 0 {
			t = t.Width(width)
		}

		// Cells carry their own colour from the inline renderer, so the table
		// styles above set only geometry. Header emphasis is baked into the
		// rendered text for the same reason.
		headerBase := lipgloss.NewStyle().
			Foreground(lipgloss.Color(pal.TableHead)).
			Bold(true)
		headers := make([]string, len(tbl.Headers))
		for i, h := range tbl.Headers {
			headers[i] = in.render(h, headerBase)
		}
		t = t.Headers(headers...)

		cellBase := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Text))
		for _, row := range tbl.Rows {
			cells := make([]string, len(row))
			for i, c := range row {
				if strings.TrimSpace(c) == "" {
					cells[i] = ""
					continue
				}
				cells[i] = in.render(c, cellBase)
			}
			t = t.Row(cells...)
		}
		return t.String()
	}

	out := build(0)
	if maxWidth > 0 && blockWidth(out) > maxWidth {
		out = build(maxWidth)
	}
	return strings.TrimRight(out, "\n")
}

// blockWidth is the display width of the widest line in s.
func blockWidth(s string) int {
	w := 0
	for _, line := range strings.Split(s, "\n") {
		if lw := ansi.StringWidth(line); lw > w {
			w = lw
		}
	}
	return w
}
