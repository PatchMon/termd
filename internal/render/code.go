package render

import (
	"strings"
	"sync"

	"github.com/PatchMon/termd/internal/theme"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// minCodeWidth is the narrowest frame worth drawing; below this the borders
// cost more than they convey and we fall back to bare indented code.
const minCodeWidth = 24

// renderCode draws a fenced code block inside a labelled frame.
//
// glamour renders code blocks as loosely indented text whose background is
// nominally set but visually indistinguishable from the terminal's own, so a
// block has no edges and no language cue. Framing it ourselves also means the
// caller knows the block's exact line extent, which is what makes copy
// anchoring reliable.
func renderCode(code, lang string, pal theme.Palette, prof termenv.Profile, width int) string {
	code = strings.TrimRight(code, "\n")
	if width < minCodeWidth {
		return indentPlain(code, 2)
	}

	// Two border columns plus a space of padding on each side.
	inner := width - 4

	lines := highlight(code, lang, pal, prof)

	// Wrap rather than truncate: losing the tail of a long line silently is
	// worse for a reader than an extra row.
	var wrapped []string
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if ansi.StringWidth(l) <= inner {
			wrapped = append(wrapped, l)
			continue
		}
		wrapped = append(wrapped, strings.Split(ansi.Hardwrap(l, inner, false), "\n")...)
	}

	border := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.CodeFrame))
	label := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.CodeLabel))

	var b strings.Builder

	// Top border carries the language, e.g. ┌─ go ─────────┐
	b.WriteString(border.Render("┌─"))
	used := 2
	if tag := strings.TrimSpace(lang); tag != "" && len(tag)+4 < width {
		b.WriteString(label.Render(" " + tag + " "))
		used += len(tag) + 2
	}
	if fill := width - used - 1; fill > 0 {
		b.WriteString(border.Render(strings.Repeat("─", fill)))
	}
	b.WriteString(border.Render("┐"))
	b.WriteString("\n")

	pad := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.CodeBlock))
	for _, l := range wrapped {
		gap := inner - ansi.StringWidth(l)
		if gap < 0 {
			gap = 0
		}
		b.WriteString(border.Render("│"))
		b.WriteString(pad.Render(" "))
		b.WriteString(l)
		b.WriteString(strings.Repeat(" ", gap))
		b.WriteString(pad.Render(" "))
		b.WriteString(border.Render("│"))
		b.WriteString("\n")
	}

	b.WriteString(border.Render("└" + strings.Repeat("─", width-2) + "┘"))
	return b.String()
}

// highlight runs code through chroma and splits the result into lines. On any
// failure the plain source is returned, so an unknown language degrades to
// uncoloured code rather than to an error.
func highlight(code, lang string, pal theme.Palette, prof termenv.Profile) []string {
	plain := strings.Split(code, "\n")

	formatter := chromaFormatter(prof)
	if formatter == nil {
		return plain
	}

	lexer := lexers.Get(lang)
	if lexer == nil && lang != "" {
		lexer = lexers.Match("file." + lang)
	}
	if lexer == nil {
		lexer = lexers.Analyse(code)
	}
	if lexer == nil {
		return plain
	}
	lexer = chroma.Coalesce(lexer)

	iter, err := lexer.Tokenise(nil, code)
	if err != nil {
		return plain
	}
	var buf strings.Builder
	if err := formatter.Format(&buf, chromaStyle(pal), iter); err != nil {
		return plain
	}
	return strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
}

// chromaFormatter picks a formatter matching the terminal's colour depth.
// Ascii means no colour is available, so highlighting is skipped entirely.
func chromaFormatter(prof termenv.Profile) chroma.Formatter {
	switch prof {
	case termenv.TrueColor:
		return formatters.Get("terminal16m")
	case termenv.ANSI256:
		return formatters.Get("terminal256")
	case termenv.ANSI:
		return formatters.Get("terminal16")
	default:
		return nil
	}
}

var (
	styleCache   = map[bool]*chroma.Style{}
	styleCacheMu sync.Mutex
)

// chromaStyle builds a chroma style from the palette so that code colours and
// document colours come from one place. Styles are cached per palette variant
// because building one parses every colour string.
func chromaStyle(pal theme.Palette) *chroma.Style {
	styleCacheMu.Lock()
	defer styleCacheMu.Unlock()
	if s, ok := styleCache[pal.Dark]; ok {
		return s
	}

	entries := chroma.StyleEntries{
		chroma.Text:                pal.CodeBlock,
		chroma.Error:               pal.SynError,
		chroma.Comment:             "italic " + pal.SynComment,
		chroma.CommentPreproc:      pal.SynKeyword,
		chroma.Keyword:             pal.SynKeyword,
		chroma.KeywordConstant:     pal.SynConst,
		chroma.KeywordDeclaration:  pal.SynKeyword,
		chroma.KeywordNamespace:    pal.SynKeyword,
		chroma.KeywordType:         pal.SynType,
		chroma.Operator:            pal.SynOperator,
		chroma.Punctuation:         pal.SynPunct,
		chroma.Name:                pal.SynVar,
		chroma.NameAttribute:       pal.SynVar,
		chroma.NameBuiltin:         pal.SynType,
		chroma.NameClass:           "bold " + pal.SynType,
		chroma.NameConstant:        pal.SynConst,
		chroma.NameDecorator:       pal.SynFunc,
		chroma.NameException:       pal.SynError,
		chroma.NameFunction:        pal.SynFunc,
		chroma.NameNamespace:       pal.SynType,
		chroma.NameTag:             pal.SynKeyword,
		chroma.LiteralString:       pal.SynString,
		chroma.LiteralStringEscape: pal.SynConst,
		chroma.LiteralNumber:       pal.SynNumber,
		chroma.GenericDeleted:      pal.SynError,
		chroma.GenericInserted:     pal.SynComment,
		chroma.GenericEmph:         "italic",
		chroma.GenericStrong:       "bold",
		chroma.GenericSubheading:   pal.Muted,
	}

	s, err := chroma.NewStyle("termd", entries)
	if err != nil {
		s = styles.Fallback
	}
	styleCache[pal.Dark] = s
	return s
}

// indentPlain indents every line by n spaces, used when the pane is too narrow
// to frame a code block.
func indentPlain(s string, n int) string {
	pad := strings.Repeat(" ", n)
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = pad + lines[i]
	}
	return strings.Join(lines, "\n")
}
