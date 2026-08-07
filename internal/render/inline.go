package render

import (
	"os"
	"strconv"
	"strings"

	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuin/goldmark-emoji/definition"
)

// inliner renders inline markdown (emphasis, code spans, links, emoji) to
// ANSI. glamour owns this for prose; we need our own for the blocks we render
// directly — table cells and alert callouts — where glamour's block machinery
// would impose margins and newlines we cannot use.
//
// Nesting composes by inheritance rather than by wrapping already-styled text:
// each construct refines the style passed down and only leaf text is rendered.
// Wrapping would emit a reset at the end of the inner span and silently
// terminate the outer style.
type inliner struct {
	pal        theme.Palette
	emoji      definition.Emojis
	hyperlinks bool
}

func newInliner(pal theme.Palette) *inliner {
	return &inliner{
		pal:        pal,
		emoji:      definition.Github(),
		hyperlinks: hyperlinksSupported(),
	}
}

// render renders s using base as the starting style.
func (r *inliner) render(s string, base lipgloss.Style) string {
	var b strings.Builder
	i := 0
	flushed := 0

	// Leaf text accumulates until a construct interrupts it, so that a run of
	// plain characters becomes one styled span instead of one per rune.
	flush := func(upto int) {
		if upto > flushed {
			b.WriteString(base.Render(s[flushed:upto]))
		}
	}

	for i < len(s) {
		switch {
		case s[i] == '\\' && i+1 < len(s) && isPunct(s[i+1]):
			flush(i)
			b.WriteString(base.Render(string(s[i+1])))
			i += 2
			flushed = i

		case s[i] == '`':
			n := 1
			for i+n < len(s) && s[i+n] == '`' {
				n++
			}
			fence := s[i : i+n]
			end := strings.Index(s[i+n:], fence)
			if end < 0 {
				i += n
				continue
			}
			flush(i)
			code := strings.TrimSpace(s[i+n : i+n+end])
			st := base.
				Foreground(lipgloss.Color(r.pal.Code)).
				Bold(false).Italic(false)
			if r.pal.CodeBg != "" {
				st = st.Background(lipgloss.Color(r.pal.CodeBg))
			}
			b.WriteString(st.Render(" " + code + " "))
			i = i + n + end + n
			flushed = i

		case strings.HasPrefix(s[i:], "***"), strings.HasPrefix(s[i:], "___"):
			d := s[i : i+3]
			end := strings.Index(s[i+3:], d)
			if end < 0 {
				i += 3
				continue
			}
			flush(i)
			b.WriteString(r.render(s[i+3:i+3+end], base.Bold(true).Italic(true)))
			i = i + 3 + end + 3
			flushed = i

		case strings.HasPrefix(s[i:], "**"), strings.HasPrefix(s[i:], "__"):
			d := s[i : i+2]
			end := strings.Index(s[i+2:], d)
			if end < 0 {
				i += 2
				continue
			}
			flush(i)
			b.WriteString(r.render(s[i+2:i+2+end], base.Bold(true)))
			i = i + 2 + end + 2
			flushed = i

		case strings.HasPrefix(s[i:], "~~"):
			end := strings.Index(s[i+2:], "~~")
			if end < 0 {
				i += 2
				continue
			}
			flush(i)
			st := base.Strikethrough(true).Faint(true)
			b.WriteString(r.render(s[i+2:i+2+end], st))
			i = i + 2 + end + 2
			flushed = i

		case s[i] == '*' || s[i] == '_':
			d := s[i]
			end := strings.IndexByte(s[i+1:], d)
			if end < 0 {
				i++
				continue
			}
			flush(i)
			b.WriteString(r.render(s[i+1:i+1+end], base.Italic(true)))
			i = i + 1 + end + 1
			flushed = i

		case s[i] == '!' && i+1 < len(s) && s[i+1] == '[':
			alt, _, next, ok := parseLink(s, i+1)
			if !ok {
				i++
				continue
			}
			flush(i)
			st := base.Foreground(lipgloss.Color(r.pal.Muted))
			b.WriteString(st.Render("🖼 "))
			b.WriteString(r.render(alt, st))
			i = next
			flushed = i

		case s[i] == '[':
			label, url, next, ok := parseLink(s, i)
			if !ok {
				i++
				continue
			}
			flush(i)
			st := base.Foreground(lipgloss.Color(r.pal.Link)).Underline(true)
			inner := r.render(label, st)
			// Where the terminal supports it the label carries the URL, so
			// the raw address never has to take up room on screen.
			if r.hyperlinks && url != "" {
				b.WriteString(osc8(url, inner))
			} else {
				b.WriteString(inner)
			}
			i = next
			flushed = i

		case s[i] == ':':
			name, next, ok := parseEmoji(s, i)
			if !ok {
				i++
				continue
			}
			em, found := r.emoji.Get(name)
			if !found || !em.IsUnicode() {
				i++
				continue
			}
			flush(i)
			b.WriteString(base.Render(string(em.Unicode)))
			i = next
			flushed = i

		default:
			i++
		}
	}
	flush(len(s))
	return b.String()
}

func isPunct(c byte) bool {
	return strings.IndexByte("\\`*_{}[]()#+-.!|~<>", c) >= 0
}

// parseLink parses "[label](url)" starting at the opening bracket, returning
// the label, the URL, and the index just past the closing paren.
func parseLink(s string, i int) (label, url string, next int, ok bool) {
	if i >= len(s) || s[i] != '[' {
		return "", "", 0, false
	}
	depth := 0
	close := -1
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				close = j
			}
		}
		if close >= 0 {
			break
		}
	}
	if close < 0 || close+1 >= len(s) || s[close+1] != '(' {
		return "", "", 0, false
	}
	end := strings.IndexByte(s[close+2:], ')')
	if end < 0 {
		return "", "", 0, false
	}
	label = s[i+1 : close]
	url = strings.TrimSpace(s[close+2 : close+2+end])
	// Drop a link title: [text](url "title").
	if q := strings.IndexAny(url, ` "'`); q >= 0 {
		url = strings.TrimSpace(url[:q])
	}
	return label, url, close + 2 + end + 1, true
}

// parseEmoji parses a ":shortcode:" starting at the opening colon.
func parseEmoji(s string, i int) (name string, next int, ok bool) {
	const maxShortcode = 40
	for j := i + 1; j < len(s) && j-i <= maxShortcode; j++ {
		c := s[j]
		if c == ':' {
			if j == i+1 {
				return "", 0, false
			}
			return s[i+1 : j], j + 1, true
		}
		if !isShortcodeByte(c) {
			return "", 0, false
		}
	}
	return "", 0, false
}

// isShortcodeByte reports whether c may appear inside an emoji shortcode.
func isShortcodeByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z',
		c >= 'A' && c <= 'Z',
		c >= '0' && c <= '9',
		c == '_', c == '+', c == '-':
		return true
	default:
		return false
	}
}

// osc8 wraps label in an OSC 8 hyperlink escape so the text itself becomes
// clickable and the URL need not be printed.
func osc8(url, label string) string {
	return "\x1b]8;;" + url + "\x1b\\" + label + "\x1b]8;;\x1b\\"
}

// hyperlinksSupported reports whether the terminal understands OSC 8.
//
// This is an allowlist rather than a probe: terminals that do not know the
// sequence mostly ignore it, but a few older ones print the payload as text,
// which would be worse than showing a plain URL. TERMD_HYPERLINKS overrides.
func hyperlinksSupported() bool {
	if v, ok := os.LookupEnv("TERMD_HYPERLINKS"); ok {
		on, err := strconv.ParseBool(strings.TrimSpace(v))
		return err == nil && on
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("WT_SESSION") != "" {
		return true
	}
	switch strings.ToLower(os.Getenv("TERM_PROGRAM")) {
	case "iterm.app", "wezterm", "ghostty", "vscode", "hyper", "rio":
		return true
	}
	if term := os.Getenv("TERM"); strings.Contains(term, "kitty") || strings.Contains(term, "wezterm") {
		return true
	}
	// VTE learned OSC 8 in 0.50.
	if v := os.Getenv("VTE_VERSION"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 5000 {
			return true
		}
	}
	return false
}
