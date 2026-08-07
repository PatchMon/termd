// Package theme holds the colour palette shared by the markdown renderer and
// the TUI chrome. Colours live here rather than being scattered as hex
// literals so that light and dark terminals can be served from one definition.
package theme

import (
	"os"
	"strings"

	"github.com/muesli/termenv"
)

// Palette is the full set of colours used to paint a document and its chrome.
//
// The fields are grouped by role, not by hue. Renderers should reach for the
// role they mean ("this is a heading rule") rather than picking a colour that
// happens to look right, so that a second palette can be swapped in without
// auditing every call site.
type Palette struct {
	// Dark reports whether this palette targets a dark terminal background.
	// Renderers use it for the handful of decisions that cannot be expressed
	// as a colour, such as how far to tint a zebra stripe.
	Dark bool

	// Document body.
	Text  string // default prose
	Muted string // de-emphasised prose: URLs, captions, completed tasks
	Faint string // barely-there furniture: rules, table borders

	// Headings. Hierarchy is carried by weight and rules, so H1 and H2 share
	// Heading and only the accompanying rule differs; deeper levels step down
	// through HeadingSub to avoid a rainbow of competing hues.
	Heading    string
	HeadingSub string
	Rule       string // horizontal rules and heading underlines

	// Inline and block code.
	Code       string // inline code foreground
	CodeBg     string // inline code background pill
	CodeBlock  string // code block foreground fallback
	CodeFrame  string // code block border
	CodeLabel  string // language label in the code block frame
	CodeGutter string // line numbers

	// Syntax highlighting. These drive the chroma style, so that code colours
	// come from the same palette as everything else rather than from a
	// separately-tuned upstream theme that would drift from the document.
	SynKeyword  string
	SynType     string
	SynFunc     string
	SynString   string
	SynNumber   string
	SynComment  string
	SynVar      string
	SynConst    string
	SynOperator string
	SynPunct    string
	SynError    string

	// Links.
	Link    string // link label
	LinkURL string // raw URL when it has to be shown

	// Structure.
	Bullet      string // unordered list markers
	Number      string // ordered list markers
	TaskDone    string // ticked checkbox
	TaskTodo    string // unticked checkbox
	QuoteBar    string // blockquote left rule
	QuoteText   string // blockquote body
	TableHead   string // table header text
	TableBrd    string // table borders
	TableStripe string // zebra tint, empty to disable

	// Alert callouts, keyed to the GFM alert kinds.
	Note      string
	Tip       string
	Important string
	Warning   string
	Caution   string

	// TUI chrome.
	Accent            string // focus colour: active pane, selection, cursor
	Bg                string // content pane background, empty to inherit terminal
	SidebarBg         string
	HeaderBg          string
	Border            string
	SelBg             string // sidebar selection background
	SearchBg          string // search match background
	SearchFg          string // search match foreground
	CurrentBg         string // current search match background
	ScrollBg          string
	ScrollThumb       string
	ScrollThumbActive string
	Success           string // copy confirmation
	Error             string
}

// Dark is the default palette, tuned for dark terminals. The hues follow the
// One Dark family that the TUI chrome already used, with headings pulled onto
// a single warm accent so that depth reads as weight rather than colour.
func Dark() Palette {
	return Palette{
		Dark:  true,
		Text:  "#d4d4d4",
		Muted: "#8b939f",
		Faint: "#454b57",

		Heading:    "#e5c07b",
		HeadingSub: "#c8cdd6",
		Rule:       "#3e4451",

		Code:       "#e0a072",
		CodeBg:     "#2d323b",
		CodeBlock:  "#d4d4d4",
		CodeFrame:  "#3a4150",
		CodeLabel:  "#7f8794",
		CodeGutter: "#4b5263",

		SynKeyword:  "#c678dd",
		SynType:     "#4ec9b0",
		SynFunc:     "#dcdcaa",
		SynString:   "#ce9178",
		SynNumber:   "#b5cea8",
		SynComment:  "#6a9955",
		SynVar:      "#9cdcfe",
		SynConst:    "#4fc1ff",
		SynOperator: "#c4c9d4",
		SynPunct:    "#a9b1bd",
		SynError:    "#e06c75",

		Link:    "#4ec9b0",
		LinkURL: "#5f7f78",

		Bullet:    "#61afef",
		Number:    "#61afef",
		TaskDone:  "#98c379",
		TaskTodo:  "#7f8794",
		QuoteBar:  "#5c6370",
		QuoteText: "#a6adba",

		TableHead:   "#e5c07b",
		TableBrd:    "#4b5263",
		TableStripe: "#23272f",

		Note:      "#61afef",
		Tip:       "#98c379",
		Important: "#c678dd",
		Warning:   "#e5c07b",
		Caution:   "#e06c75",

		Accent:            "#56b6c2",
		Bg:                "",
		SidebarBg:         "#21252b",
		HeaderBg:          "#282c34",
		Border:            "#323842",
		SelBg:             "#3a3f4b",
		SearchBg:          "#e5c07b",
		SearchFg:          "#282c34",
		CurrentBg:         "#61afef",
		ScrollBg:          "#1e2127",
		ScrollThumb:       "#5c6370",
		ScrollThumbActive: "#828997",
		Success:           "#98c379",
		Error:             "#e06c75",
	}
}

// Light is the counterpart for light terminals. It is not a mechanical
// inversion of Dark: contrast ratios on white need darker, less saturated
// foregrounds than a straight flip would give.
func Light() Palette {
	return Palette{
		Dark:  false,
		Text:  "#24292f",
		Muted: "#57606a",
		Faint: "#d0d7de",

		Heading:    "#953800",
		HeadingSub: "#24292f",
		Rule:       "#d0d7de",

		Code:       "#a3374a",
		CodeBg:     "#eff1f3",
		CodeBlock:  "#24292f",
		CodeFrame:  "#d0d7de",
		CodeLabel:  "#57606a",
		CodeGutter: "#8c959f",

		SynKeyword:  "#cf222e",
		SynType:     "#0550ae",
		SynFunc:     "#8250df",
		SynString:   "#0a3069",
		SynNumber:   "#0550ae",
		SynComment:  "#6e7781",
		SynVar:      "#24292f",
		SynConst:    "#0550ae",
		SynOperator: "#24292f",
		SynPunct:    "#57606a",
		SynError:    "#cf222e",

		Link:    "#0a6b5f",
		LinkURL: "#6e8b86",

		Bullet:    "#0550ae",
		Number:    "#0550ae",
		TaskDone:  "#1a7f37",
		TaskTodo:  "#57606a",
		QuoteBar:  "#afb8c1",
		QuoteText: "#57606a",

		TableHead:   "#953800",
		TableBrd:    "#afb8c1",
		TableStripe: "#f6f8fa",

		Note:      "#0550ae",
		Tip:       "#1a7f37",
		Important: "#8250df",
		Warning:   "#9a6700",
		Caution:   "#cf222e",

		Accent:            "#0969da",
		Bg:                "",
		SidebarBg:         "#f6f8fa",
		HeaderBg:          "#eaeef2",
		Border:            "#d0d7de",
		SelBg:             "#dde4ec",
		SearchBg:          "#fae17d",
		SearchFg:          "#24292f",
		CurrentBg:         "#a2d2fb",
		ScrollBg:          "#eff1f3",
		ScrollThumb:       "#afb8c1",
		ScrollThumbActive: "#8c959f",
		Success:           "#1a7f37",
		Error:             "#cf222e",
	}
}

// Detect picks a palette for the current terminal.
//
// TERMD_THEME (dark|light) wins when set, because background probing is
// unreliable over SSH and inside multiplexers that swallow the OSC 11 reply.
// Otherwise termenv is asked, which falls back to assuming dark when it cannot
// tell — the safer guess, since dark terminals are the common case and a dark
// palette on a light background merely looks washed out rather than vanishing.
func Detect() Palette {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TERMD_THEME"))) {
	case "light":
		return Light()
	case "dark":
		return Dark()
	}

	if termenv.NewOutput(os.Stdout).HasDarkBackground() {
		return Dark()
	}
	return Light()
}
