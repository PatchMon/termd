package render

import (
	"strings"

	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/lipgloss"
)

func boolPtr(b bool) *bool    { return &b }
func strPtr(s string) *string { return &s }
func uintPtr(u uint) *uint    { return &u }

// docMargin is the left indent glamour applies to every block. Blocks we
// render ourselves match it so prose and framed content share a left edge.
const docMargin = 2

// tint renders s in colour c as a standalone escape run, for use inside
// glamour prefix/suffix strings. glamour applies the owning element's style to
// those strings, so a bullet would otherwise take the colour of the whole list
// item; embedding the escapes keeps the marker and its text independent.
func tint(s, c string) string {
	if c == "" {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(s)
}

// customStyle builds the glamour style for a palette and pane width.
//
// The design rules, in response to how the previous style read on screen:
//
//   - Headings carry no underline. An underlined blue H2 is visually identical
//     to a link, which is exactly what links look like two lines further down.
//   - Depth is signalled by weight, spacing and a rule under the title, not by
//     rotating through six hues. Six competing heading colours read as noise.
//   - Rules span the pane instead of a fixed-length string that stopped a third
//     of the way across a wide terminal.
//   - Link URLs recede so the label reads first. glamour sets SkipHref in its
//     parser, so the URL cannot be suppressed from a style config, but it can
//     be pushed into the background.
func customStyle(pal theme.Palette, width int) ansi.StyleConfig {
	if width < 20 {
		width = 20
	}
	ruleWidth := width - docMargin*2
	if ruleWidth < 8 {
		ruleWidth = 8
	}

	// The heading rule sits in the H1 block suffix, tinted independently so it
	// reads as furniture rather than as more heading.
	h1Rule := "\n" + tint(strings.Repeat("━", ruleWidth), pal.Rule)

	return ansi.StyleConfig{
		Document: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color: strPtr(pal.Text),
			},
			Margin: uintPtr(docMargin),
		},

		BlockQuote: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color:  strPtr(pal.QuoteText),
				Italic: boolPtr(true),
			},
			Indent:      uintPtr(1),
			IndentToken: strPtr(tint("┃", pal.QuoteBar) + " "),
		},

		Paragraph: ansi.StyleBlock{},

		List: ansi.StyleList{
			StyleBlock: ansi.StyleBlock{
				StylePrimitive: ansi.StylePrimitive{
					Color: strPtr(pal.Text),
				},
			},
			LevelIndent: docMargin,
		},

		Heading: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				BlockSuffix: "\n",
				Color:       strPtr(pal.Heading),
				Bold:        boolPtr(true),
			},
		},

		// H1 is the document title: bold, warm, and ruled off.
		H1: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color:       strPtr(pal.Heading),
				Bold:        boolPtr(true),
				BlockSuffix: h1Rule,
			},
		},

		// H2 shares H1's colour and weight; the missing rule and the blank
		// line above are what separate them.
		H2: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				BlockPrefix: "\n",
				Color:       strPtr(pal.Heading),
				Bold:        boolPtr(true),
			},
		},

		// H3 and below step down in colour weight rather than changing hue.
		H3: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color: strPtr(pal.HeadingSub),
				Bold:  boolPtr(true),
			},
		},
		H4: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color: strPtr(pal.HeadingSub),
				Bold:  boolPtr(true),
			},
		},
		H5: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color: strPtr(pal.Muted),
				Bold:  boolPtr(true),
			},
		},
		H6: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Color:  strPtr(pal.Muted),
				Italic: boolPtr(true),
			},
		},

		Text: ansi.StylePrimitive{},

		Strikethrough: ansi.StylePrimitive{
			CrossedOut: boolPtr(true),
			Faint:      boolPtr(true),
		},
		Emph: ansi.StylePrimitive{
			Italic: boolPtr(true),
		},
		Strong: ansi.StylePrimitive{
			Bold: boolPtr(true),
		},

		HorizontalRule: ansi.StylePrimitive{
			Color:  strPtr(pal.Rule),
			Format: "\n" + strings.Repeat("─", ruleWidth) + "\n",
		},

		Item: ansi.StylePrimitive{
			BlockPrefix: tint("•", pal.Bullet) + " ",
		},
		Enumeration: ansi.StylePrimitive{
			BlockPrefix: tint(".", pal.Number) + " ",
			Color:       strPtr(pal.Text),
		},

		Task: ansi.StyleTask{
			StylePrimitive: ansi.StylePrimitive{},
			Ticked:         tint("✓", pal.TaskDone) + " ",
			Unticked:       tint("○", pal.TaskTodo) + " ",
		},

		// Link is the raw href; LinkText is the label. Keeping the href dim is
		// the only lever a style config has over glamour printing both.
		Link: ansi.StylePrimitive{
			Color: strPtr(pal.LinkURL),
		},
		LinkText: ansi.StylePrimitive{
			Color:     strPtr(pal.Link),
			Underline: boolPtr(true),
		},

		Image: ansi.StylePrimitive{
			Color: strPtr(pal.LinkURL),
		},
		ImageText: ansi.StylePrimitive{
			Color:  strPtr(pal.Muted),
			Format: "🖼 {{.text}}",
		},

		Code: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{
				Prefix:          " ",
				Suffix:          " ",
				Color:           strPtr(pal.Code),
				BackgroundColor: strPtr(pal.CodeBg),
			},
		},

		// Code blocks never reach glamour: the assembler pulls fenced code out
		// and frames it. This entry only covers indented code blocks.
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{
				StylePrimitive: ansi.StylePrimitive{
					Color: strPtr(pal.CodeBlock),
				},
				Margin: uintPtr(docMargin),
			},
		},

		// Likewise tables, which the assembler renders with real box drawing.
		Table: ansi.StyleTable{
			StyleBlock: ansi.StyleBlock{
				StylePrimitive: ansi.StylePrimitive{
					Color: strPtr(pal.Text),
				},
			},
			CenterSeparator: strPtr("┼"),
			ColumnSeparator: strPtr("│"),
			RowSeparator:    strPtr("─"),
		},

		DefinitionList: ansi.StyleBlock{},
		DefinitionTerm: ansi.StylePrimitive{
			Color: strPtr(pal.HeadingSub),
			Bold:  boolPtr(true),
		},
		DefinitionDescription: ansi.StylePrimitive{
			BlockPrefix: "\n  ",
			Color:       strPtr(pal.Muted),
		},

		HTMLBlock: ansi.StyleBlock{},
		HTMLSpan:  ansi.StyleBlock{},
	}
}
