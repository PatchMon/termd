package render

import (
	"strings"
	"testing"

	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

const goSample = `package main

import "fmt"

func main() {
    // greet
    fmt.Println("Hello from termd!")
}`

func TestRenderCodeFramesToExactWidth(t *testing.T) {
	const width = 60
	out := renderCode(goSample, "go", theme.Dark(), termenv.TrueColor, width)

	for i, line := range strings.Split(out, "\n") {
		if got := ansi.StringWidth(line); got != width {
			t.Errorf("line %d width = %d, want %d: %q", i, got, width, ansi.Strip(line))
		}
	}
}

func TestRenderCodeShowsLanguageLabel(t *testing.T) {
	out := ansi.Strip(renderCode(goSample, "go", theme.Dark(), termenv.TrueColor, 60))
	first := strings.Split(out, "\n")[0]
	if !strings.Contains(first, " go ") {
		t.Errorf("top border missing language label: %q", first)
	}
	if !strings.HasPrefix(first, "┌") || !strings.HasSuffix(first, "┐") {
		t.Errorf("top border malformed: %q", first)
	}
}

// Long lines must wrap inside the frame rather than push past it, which is how
// code currently overflows the pane.
func TestRenderCodeWrapsLongLines(t *testing.T) {
	const width = 40
	long := "const x = \"" + strings.Repeat("y", 200) + "\""
	out := renderCode(long, "go", theme.Dark(), termenv.TrueColor, width)

	lines := strings.Split(out, "\n")
	if len(lines) < 6 {
		t.Errorf("expected the long line to wrap over several rows, got %d rows", len(lines))
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got != width {
			t.Errorf("line %d width = %d, want %d", i, got, width)
		}
	}
}

func TestRenderCodePreservesContent(t *testing.T) {
	out := ansi.Strip(renderCode(goSample, "go", theme.Dark(), termenv.TrueColor, 70))
	for _, want := range []string{"package main", "func main()", "Hello from termd!"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lost %q", want)
		}
	}
}

func TestRenderCodeUnknownLanguageDegrades(t *testing.T) {
	out := ansi.Strip(renderCode("some ::: nonsense", "notalanguage", theme.Dark(), termenv.TrueColor, 50))
	if !strings.Contains(out, "some ::: nonsense") {
		t.Errorf("content lost for unknown language: %q", out)
	}
}

func TestRenderCodeNarrowPaneFallsBack(t *testing.T) {
	out := renderCode(goSample, "go", theme.Dark(), termenv.TrueColor, 10)
	if strings.Contains(out, "┌") {
		t.Error("should not draw a frame that narrow")
	}
	if !strings.Contains(out, "package main") {
		t.Error("content lost in narrow fallback")
	}
}

func TestRenderCodeAsciiProfileHasNoEscapes(t *testing.T) {
	out := renderCode(goSample, "go", theme.Dark(), termenv.Ascii, 60)
	if out != ansi.Strip(out) {
		t.Error("emitted escape sequences on a profile with no colour support")
	}
}

// Visual check: go test ./internal/render -run TestShowCode -v
func TestShowCode(t *testing.T) {
	if !testing.Verbose() {
		t.Skip("visual check; run with -v")
	}
	t.Log("\n" + renderCode(goSample, "go", theme.Dark(), termenv.TrueColor, 64))
}
