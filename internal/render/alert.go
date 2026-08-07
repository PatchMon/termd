package render

import (
	"strings"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// alertStyle is the presentation for one GFM alert kind.
type alertStyle struct {
	icon  string
	title string
}

// alertStyles maps the five kinds GitHub defines. The glyphs are all BMP
// symbols that terminals render single-width, so the bar stays aligned without
// having to measure emoji.
var alertStyles = map[string]alertStyle{
	"NOTE":      {icon: "ℹ", title: "Note"},
	"TIP":       {icon: "✦", title: "Tip"},
	"IMPORTANT": {icon: "✱", title: "Important"},
	"WARNING":   {icon: "⚠", title: "Warning"},
	"CAUTION":   {icon: "✖", title: "Caution"},
}

// alertColor picks the palette entry for a kind.
func alertColor(kind string, pal theme.Palette) string {
	switch kind {
	case "NOTE":
		return pal.Note
	case "TIP":
		return pal.Tip
	case "IMPORTANT":
		return pal.Important
	case "WARNING":
		return pal.Warning
	case "CAUTION":
		return pal.Caution
	default:
		return pal.Muted
	}
}

// renderAlert draws a GFM alert as a coloured callout with a left bar and a
// titled first line. Without this the alert falls through to glamour as an
// ordinary blockquote, which renders the literal "[!WARNING]" marker as body
// text and loses the distinction between the five kinds entirely.
func renderAlert(a *mdutil.Alert, pal theme.Palette, in *inliner, width int) string {
	if a == nil {
		return ""
	}
	st, ok := alertStyles[a.Kind]
	if !ok {
		st = alertStyle{icon: "•", title: strings.ToTitle(a.Kind)}
	}
	col := lipgloss.Color(alertColor(a.Kind, pal))

	bar := lipgloss.NewStyle().Foreground(col).Render("┃") + " "
	const barWidth = 2

	inner := width - barWidth
	if inner < 12 {
		inner = 12
	}

	var b strings.Builder
	b.WriteString(bar)
	b.WriteString(lipgloss.NewStyle().Foreground(col).Bold(true).
		Render(st.icon + "  " + st.title))

	body := strings.TrimSpace(a.Body)
	if body == "" {
		return b.String()
	}

	textStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.QuoteText))
	for _, para := range strings.Split(body, "\n") {
		if strings.TrimSpace(para) == "" {
			b.WriteString("\n" + strings.TrimRight(bar, " "))
			continue
		}
		rendered := in.render(para, textStyle)
		for _, line := range strings.Split(ansi.Wrap(rendered, inner, " "), "\n") {
			b.WriteString("\n" + bar + line)
		}
	}
	return b.String()
}
