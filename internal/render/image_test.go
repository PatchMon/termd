package render

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatchMon/termd/internal/termimg"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/charmbracelet/x/ansi"
)

// imageFixture writes a PNG into dir and returns the document source that
// references it.
func imageFixture(t *testing.T, dir string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 200, A: 255}) //nolint:gosec // test data
		}
	}
	f, err := os.Create(filepath.Join(dir, "shot.png")) //nolint:gosec // G304: test-controlled temp dir
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // test cleanup
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return "# Doc\n\nBefore.\n\n![A screenshot](./shot.png)\n\nAfter.\n"
}

func buildWithProtocol(t *testing.T, p termimg.Protocol, width int) *Document {
	t.Helper()
	dir := t.TempDir()
	src := imageFixture(t, dir, 320, 160)

	r := New(theme.Dark())
	r.SetBaseDir(dir)
	r.SetProtocol(p)

	doc, err := r.Build([]string{src}, nil, width)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// With a graphics protocol available the image occupies real rows; without one
// it degrades to the single-line callout.
func TestBuildRendersInlineImage(t *testing.T) {
	doc := buildWithProtocol(t, termimg.ProtoKitty, 100)

	if len(doc.Images) != 1 {
		t.Fatalf("got %d images, want 1", len(doc.Images))
	}
	im := doc.Images[0]
	if im.Rows < 2 {
		t.Errorf("inline image occupies %d rows, expected several", im.Rows)
	}
	if im.Anchored {
		t.Error("kitty images are cell-based and must not be marked anchored")
	}
	if !strings.HasSuffix(im.Target, "shot.png") {
		t.Errorf("target = %q", im.Target)
	}

	lines := strings.Split(doc.ANSI, "\n")
	if !strings.Contains(lines[im.Line], "\x1b_G") {
		t.Error("image block does not begin with a transmission escape")
	}
}

func TestBuildFallsBackToCalloutWithoutProtocol(t *testing.T) {
	doc := buildWithProtocol(t, termimg.ProtoNone, 100)

	if len(doc.Images) != 1 {
		t.Fatalf("got %d images, want 1", len(doc.Images))
	}
	if got := doc.Images[0].Rows; got != 1 {
		t.Errorf("callout occupies %d rows, want 1", got)
	}
	if !strings.Contains(ansi.Strip(doc.ANSI), "A screenshot") {
		t.Error("callout lost the alt text")
	}
}

func TestBuildMarksAnchoredProtocols(t *testing.T) {
	for _, p := range []termimg.Protocol{termimg.ProtoITerm2, termimg.ProtoSixel} {
		t.Run(p.String(), func(t *testing.T) {
			doc := buildWithProtocol(t, p, 100)
			if len(doc.Images) != 1 {
				t.Fatalf("got %d images, want 1", len(doc.Images))
			}
			if !doc.Images[0].Anchored {
				t.Error("cursor-drawn protocols must be marked anchored so the viewport can clip them")
			}
		})
	}
}

// A remote image cannot be loaded from disk, so it stays a callout rather than
// termd reaching out to the network while rendering a document.
func TestBuildDoesNotFetchRemoteImages(t *testing.T) {
	r := New(theme.Dark())
	r.SetProtocol(termimg.ProtoKitty)

	doc, err := r.Build([]string{"# Doc\n\n![Gopher](https://go.dev/x.png)\n"}, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Images) != 1 {
		t.Fatalf("got %d images, want 1", len(doc.Images))
	}
	if doc.Images[0].Rows != 1 {
		t.Error("remote image should fall back to the one-line callout")
	}
	if strings.Contains(doc.ANSI, "\x1b_G") {
		t.Error("remote image was transmitted as graphics")
	}
}

func TestBuildMissingImageFallsBack(t *testing.T) {
	r := New(theme.Dark())
	r.SetBaseDir(t.TempDir())
	r.SetProtocol(termimg.ProtoKitty)

	doc, err := r.Build([]string{"# Doc\n\n![Gone](./missing.png)\n"}, nil, 100)
	if err != nil {
		t.Fatalf("a missing image must not fail the render: %v", err)
	}
	if doc.Images[0].Rows != 1 {
		t.Error("missing image should fall back to the callout")
	}
	if !strings.Contains(ansi.Strip(doc.ANSI), "Gone") {
		t.Error("callout lost the alt text")
	}
}

// Image rows are text like any other and must respect the pane width.
func TestInlineImageRespectsPaneWidth(t *testing.T) {
	for _, width := range []int{40, 60, 100} {
		doc := buildWithProtocol(t, termimg.ProtoKitty, width)
		for i, line := range strings.Split(doc.ANSI, "\n") {
			if got := ansi.StringWidth(line); got > width {
				t.Errorf("width %d: line %d is %d columns", width, i, got)
			}
		}
	}
}

// The recorded extent must match the rows actually emitted, since the viewport
// relies on it to blank anchored images.
func TestImageExtentMatchesEmittedRows(t *testing.T) {
	for _, p := range []termimg.Protocol{termimg.ProtoKitty, termimg.ProtoITerm2, termimg.ProtoSixel} {
		t.Run(p.String(), func(t *testing.T) {
			doc := buildWithProtocol(t, p, 100)
			im := doc.Images[0]
			lines := strings.Split(doc.ANSI, "\n")

			if im.Line+im.Rows > len(lines) {
				t.Fatalf("extent %d..%d exceeds the %d rendered lines",
					im.Line, im.Line+im.Rows, len(lines))
			}
			// The row directly after the block belongs to the following
			// paragraph, so it must not carry image data.
			if after := im.Line + im.Rows; after < len(lines) {
				if strings.Contains(lines[after], "\x1b_G") || strings.Contains(lines[after], "\x1b]1337") {
					t.Error("image data spills past its recorded extent")
				}
			}
		})
	}
}
