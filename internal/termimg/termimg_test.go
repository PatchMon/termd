package termimg

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// writePNG creates a test image of the given pixel size.
func writePNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255}) //nolint:gosec // test data
		}
	}
	path := filepath.Join(t.TempDir(), "img.png")
	f, err := os.Create(path) //nolint:gosec // G304: test-controlled temp dir
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // test cleanup
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want Protocol
	}{
		{"kitty via TERM", map[string]string{"TERM": "xterm-kitty"}, ProtoKitty},
		{"kitty via window id", map[string]string{"KITTY_WINDOW_ID": "1"}, ProtoKitty},
		{"ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, ProtoKitty},
		{"wezterm", map[string]string{"TERM_PROGRAM": "WezTerm"}, ProtoKitty},
		// Cursor-anchored protocols are never auto-selected: they corrupt a
		// scrolling viewport, so detection prefers the text callout and they
		// are reachable only via an explicit TERMD_IMAGES.
		{"iterm2 not auto-selected", map[string]string{"TERM_PROGRAM": "iTerm.app"}, ProtoNone},
		{"sixel not auto-selected", map[string]string{"TERM": "foot"}, ProtoNone},

		// The terminal this project is being used from supports none of them.
		{"termius", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "Termius"}, ProtoNone},
		{"plain xterm", map[string]string{"TERM": "xterm-256color"}, ProtoNone},

		{"override off", map[string]string{"TERM": "xterm-kitty", "TERMD_IMAGES": "off"}, ProtoNone},
		{"override sixel", map[string]string{"TERM": "xterm-256color", "TERMD_IMAGES": "sixel"}, ProtoSixel},
		{"override kitty", map[string]string{"TERM_PROGRAM": "Termius", "TERMD_IMAGES": "kitty"}, ProtoKitty},
		{"override iterm2", map[string]string{"TERM_PROGRAM": "iTerm.app", "TERMD_IMAGES": "iterm2"}, ProtoITerm2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range []string{"TERM", "TERM_PROGRAM", "TERMD_IMAGES", "KITTY_WINDOW_ID",
				"WEZTERM_PANE", "GHOSTTY_RESOURCES_DIR", "KONSOLE_VERSION"} {
				t.Setenv(k, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := Detect(); got != tt.want {
				t.Errorf("Detect() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAnchored(t *testing.T) {
	// Kitty placeholders are text cells and clip normally; the other two are
	// cursor-drawn bitmaps that the viewport must suppress when partly shown.
	if ProtoKitty.Anchored() {
		t.Error("kitty should not be anchored")
	}
	if !ProtoITerm2.Anchored() || !ProtoSixel.Anchored() {
		t.Error("iterm2 and sixel must be anchored")
	}
}

func TestLoadPreservesAspectRatio(t *testing.T) {
	// 400x100 at 8x16 cells is 50x6.25 cells: wide and short.
	path := writePNG(t, 400, 100)
	im, err := Load(path, 80, 40, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	if im.Cols <= im.Rows {
		t.Errorf("wide image became %dx%d cells", im.Cols, im.Rows)
	}
	// 400/8 = 50 columns fits inside the 80 budget, so it should not shrink.
	if im.Cols != 50 {
		t.Errorf("Cols = %d, want 50", im.Cols)
	}
}

func TestLoadRespectsCellBudget(t *testing.T) {
	path := writePNG(t, 2000, 2000)
	im, err := Load(path, 40, 20, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	if im.Cols > 40 || im.Rows > 20 {
		t.Errorf("image is %dx%d cells, exceeds the 40x20 budget", im.Cols, im.Rows)
	}
	if im.Cols < 1 || im.Rows < 1 {
		t.Errorf("image collapsed to %dx%d", im.Cols, im.Rows)
	}
}

func TestLoadRejectsMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.png"), 40, 20, 8, 16); err == nil {
		t.Error("expected an error for a missing file")
	}
}

func TestLoadRejectsNonImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.png")
	if err := os.WriteFile(path, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, 40, 20, 8, 16); err == nil {
		t.Error("expected an error for undecodable data")
	}
}

// Every encoder must return exactly Rows lines so the document can account for
// the space an image occupies without knowing the protocol.
func TestEncodeReturnsExactlyRowsLines(t *testing.T) {
	path := writePNG(t, 200, 200)
	im, err := Load(path, 30, 15, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []Protocol{ProtoKitty, ProtoITerm2, ProtoSixel} {
		t.Run(p.String(), func(t *testing.T) {
			rows, err := im.Encode(p, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != im.Rows {
				t.Errorf("got %d lines, want %d", len(rows), im.Rows)
			}
		})
	}
}

func TestEncodeNoneFails(t *testing.T) {
	path := writePNG(t, 50, 50)
	im, _ := Load(path, 20, 10, 8, 16)
	if _, err := im.Encode(ProtoNone, 1); err == nil {
		t.Error("expected an error when no protocol is available")
	}
}

// The Kitty placeholder encoding is what makes images scroll with the text, so
// its structure is checked in detail.
func TestKittyPlaceholderStructure(t *testing.T) {
	path := writePNG(t, 160, 160)
	im, err := Load(path, 20, 10, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	const id = 42
	rows, err := im.Encode(ProtoKitty, id)
	if err != nil {
		t.Fatal(err)
	}

	// The transmission rides on the first row and nowhere else.
	if !strings.Contains(rows[0], "\x1b_G") {
		t.Error("first row carries no transmission escape")
	}
	for i, r := range rows[1:] {
		if strings.Contains(r, "\x1b_G") {
			t.Errorf("row %d unexpectedly re-transmits the image", i+1)
		}
	}

	// Virtual placement keyed to the cell box, with replies silenced so the
	// terminal's acknowledgement is not read back as keyboard input.
	for _, want := range []string{"a=T", "f=100", "t=d", "U=1", "q=2",
		"i=" + strconv.Itoa(id), "c=" + strconv.Itoa(im.Cols), "r=" + strconv.Itoa(im.Rows)} {
		if !strings.Contains(rows[0], want) {
			t.Errorf("transmission missing %q", want)
		}
	}

	// Every row must carry the ID in its foreground colour and exactly Cols
	// placeholder cells.
	wantFg := "\x1b[38;2;0;0;42m"
	for i, r := range rows {
		if !strings.Contains(r, wantFg) {
			t.Errorf("row %d does not encode the image ID in its colour", i)
		}
		if got := strings.Count(r, placeholder); got != im.Cols {
			t.Errorf("row %d has %d placeholder cells, want %d", i, got, im.Cols)
		}
	}
}

// Each cell must name its own row and column, so the terminal can place the
// right slice of the image behind it.
func TestKittyDiacriticsAddressCells(t *testing.T) {
	path := writePNG(t, 80, 80)
	im, err := Load(path, 10, 5, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := im.Encode(ProtoKitty, 1)
	if err != nil {
		t.Fatal(err)
	}

	for r, row := range rows {
		cells := strings.Split(row, placeholder)[1:] // text following each cell
		if len(cells) != im.Cols {
			t.Fatalf("row %d: got %d cells, want %d", r, len(cells), im.Cols)
		}
		for c, cell := range cells {
			runes := []rune(cell)
			if len(runes) < 2 {
				t.Fatalf("row %d cell %d: missing diacritics", r, c)
			}
			if runes[0] != rowColumnDiacritics[r] {
				t.Errorf("row %d cell %d: row diacritic %U, want %U",
					r, c, runes[0], rowColumnDiacritics[r])
			}
			if runes[1] != rowColumnDiacritics[c] {
				t.Errorf("row %d cell %d: column diacritic %U, want %U",
					r, c, runes[1], rowColumnDiacritics[c])
			}
		}
	}
}

// The protocol caps a single escape's payload, so large images must be split.
func TestKittyChunksLargePayloads(t *testing.T) {
	path := writePNG(t, 1200, 1200)
	im, err := Load(path, 200, 100, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := im.Encode(ProtoKitty, 7)
	if err != nil {
		t.Fatal(err)
	}

	chunks := regexp.MustCompile(`\x1b_G[^;]*;`).FindAllString(rows[0], -1)
	if len(chunks) < 2 {
		t.Fatalf("expected the payload to be chunked, got %d escape(s)", len(chunks))
	}
	// Every chunk but the last says more data follows.
	if !strings.Contains(chunks[0], "m=1") {
		t.Error("first chunk should be marked as continuing")
	}
	if !strings.Contains(chunks[len(chunks)-1], "m=0") {
		t.Error("last chunk should be marked as final")
	}
	for _, payload := range strings.Split(rows[0], "\x1b\\")[:len(chunks)] {
		if i := strings.Index(payload, ";"); i >= 0 && len(payload)-i-1 > chunkSize {
			t.Errorf("a chunk carries %d bytes, over the %d limit", len(payload)-i-1, chunkSize)
		}
	}
}

func TestITerm2Structure(t *testing.T) {
	path := writePNG(t, 100, 100)
	im, err := Load(path, 20, 10, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := im.Encode(ProtoITerm2, 1)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(rows[0], "\x1b]1337;File=inline=1") {
		t.Errorf("unexpected prefix: %.40q", rows[0])
	}
	if !strings.HasSuffix(rows[0], "\a") {
		t.Error("escape is not BEL-terminated")
	}
	for _, want := range []string{"preserveAspectRatio=1", "width=" + strconv.Itoa(im.Cols),
		"height=" + strconv.Itoa(im.Rows), "size="} {
		if !strings.Contains(rows[0], want) {
			t.Errorf("missing %q", want)
		}
	}

	// The payload must be valid base64 of a real PNG.
	body := rows[0][strings.Index(rows[0], ":")+1 : len(rows[0])-1]
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		t.Fatalf("payload is not valid base64: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		t.Errorf("payload is not a decodable PNG: %v", err)
	}

	// Remaining rows are spacers reserving the vertical space.
	for i, r := range rows[1:] {
		if r != "" {
			t.Errorf("row %d should be a blank spacer, got %q", i+1, r)
		}
	}
}

func TestSixelStructure(t *testing.T) {
	path := writePNG(t, 100, 100)
	im, err := Load(path, 20, 10, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := im.Encode(ProtoSixel, 1)
	if err != nil {
		t.Fatal(err)
	}

	body := rows[0]
	if !strings.HasPrefix(body, "\x1bPq") {
		t.Errorf("missing sixel introducer: %.20q", body)
	}
	if !strings.HasSuffix(body, "\x1b\\") {
		t.Error("missing string terminator")
	}
	if !strings.Contains(body, "#0;2;") {
		t.Error("no colour registers defined")
	}
	if !strings.Contains(body, "-") {
		t.Error("no band separators emitted")
	}

	// Sixel data bytes are printable, in the range '?' to '~'.
	data := body[strings.Index(body, "#0;2;"):]
	for _, r := range data {
		if r < 0x20 && r != 0x1b {
			t.Fatalf("control byte %q in sixel data", r)
		}
	}
}

func TestCubeIndexRoundTrip(t *testing.T) {
	// A colour that sits exactly on a cube vertex must map to itself.
	for _, c := range [][3]int{{0, 0, 0}, {255, 255, 255}, {255, 0, 0}, {0, 255, 0}, {0, 0, 255}} {
		idx := cubeIndex(c[0], c[1], c[2])
		r, g, b := cubeComponents(idx)
		if r != c[0] || g != c[1] || b != c[2] {
			t.Errorf("cubeIndex(%v) -> (%d,%d,%d), want %v", c, r, g, b, c)
		}
	}
}

func TestFitDegenerateInputs(t *testing.T) {
	if c, r := fit(0, 0, 40, 20, 8, 16); c < 1 || r < 1 {
		t.Errorf("zero-sized image produced %dx%d cells", c, r)
	}
	if c, r := fit(10, 10000, 40, 20, 8, 16); r > 20 || c < 1 {
		t.Errorf("very tall image produced %dx%d cells", c, r)
	}
}
