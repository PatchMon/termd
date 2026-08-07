// Package termimg renders images through terminal graphics protocols.
//
// Three protocols are supported, and they are not equivalent:
//
//   - Kitty, using Unicode placeholders, is the only one that integrates with a
//     scrolling TUI. The image is transmitted once and then occupies ordinary
//     text cells, which the terminal composites the image behind, so it scrolls,
//     clips and reflows like any other content.
//   - iTerm2 and sixel draw a bitmap at the cursor. They cannot be clipped or
//     partially scrolled, so callers must suppress them unless the whole block
//     is on screen; Anchored reports which protocols need that treatment.
package termimg

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"
	"strings"

	// Registered for their side effect: decoding the formats documents use.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// Protocol identifies a terminal graphics protocol.
type Protocol int

const (
	// ProtoNone means the terminal cannot display images.
	ProtoNone Protocol = iota
	// ProtoKitty is the Kitty graphics protocol with Unicode placeholders.
	ProtoKitty
	// ProtoITerm2 is the iTerm2 inline image protocol.
	ProtoITerm2
	// ProtoSixel is the DEC sixel protocol.
	ProtoSixel
)

func (p Protocol) String() string {
	switch p {
	case ProtoKitty:
		return "kitty"
	case ProtoITerm2:
		return "iterm2"
	case ProtoSixel:
		return "sixel"
	default:
		return "none"
	}
}

// Anchored reports whether the protocol draws at the cursor rather than into
// text cells. Anchored images cannot be partially scrolled and must only be
// emitted when their whole block is visible.
func (p Protocol) Anchored() bool {
	return p == ProtoITerm2 || p == ProtoSixel
}

// Default cell geometry, used when the terminal will not report its own.
// Most terminals sit near a 1:2 width-to-height ratio.
const (
	defaultCellW = 8
	defaultCellH = 16
)

// Detect chooses a protocol from the environment.
//
// TERMD_IMAGES overrides: "off" disables images, or name a protocol directly
// ("kitty", "iterm2", "sixel") for terminals that cannot be identified from
// the environment alone — notably over SSH, where the outer terminal's
// variables do not survive.
func Detect() Protocol {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("TERMD_IMAGES"))); v {
	case "off", "0", "false", "none":
		return ProtoNone
	case "kitty":
		return ProtoKitty
	case "iterm2", "iterm":
		return ProtoITerm2
	case "sixel":
		return ProtoSixel
	case "":
		// Fall through to detection.
	default:
		return ProtoNone
	}

	term := os.Getenv("TERM")
	prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))

	// Kitty first: it is the only protocol that scrolls correctly, so prefer
	// it wherever it is available.
	if os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(term, "kitty") {
		return ProtoKitty
	}
	switch prog {
	case "ghostty":
		return ProtoKitty
	case "wezterm":
		return ProtoKitty
	}
	if os.Getenv("WEZTERM_PANE") != "" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return ProtoKitty
	}
	if os.Getenv("KONSOLE_VERSION") != "" {
		return ProtoKitty
	}

	// iTerm2 and sixel are deliberately not auto-selected, even though both
	// are implemented and their encoders are correct.
	//
	// They draw a bitmap at the cursor rather than into text cells, which a
	// scrolling viewport cannot accommodate. Two things go wrong and neither
	// is fixable from the encoder:
	//
	//   - The terminal advances the cursor past the image, so every line the
	//     renderer writes afterwards lands that many rows too low and the
	//     document appears to shift while scrolling.
	//   - The rows reserved beneath the image are padded to the pane width
	//     when the panes are joined, and those spaces overwrite the cells the
	//     image was drawn into, leaving it torn.
	//
	// Getting them right needs a renderer that paints images at absolute
	// positions after each frame, rather than as part of the frame. Until
	// that exists a clean text callout beats a corrupted screen, so these are
	// reachable only by setting TERMD_IMAGES explicitly.
	return ProtoNone
}

// Image is a decoded, scaled image ready to be emitted.
type Image struct {
	// Cols and Rows are the cell dimensions the image occupies.
	Cols, Rows int
	img        image.Image
}

// Load decodes the image at path and scales it to fit within maxCols by
// maxRows cells, preserving aspect ratio.
//
// The image is scaled down to exactly the pixels the terminal will show. That
// keeps the payload small, which matters because the escape sequence is part
// of the rendered document and is rewritten whenever the pane is resized.
func Load(path string, maxCols, maxRows, cellW, cellH int) (*Image, error) {
	if cellW <= 0 {
		cellW = defaultCellW
	}
	if cellH <= 0 {
		cellH = defaultCellH
	}
	if maxCols < 1 || maxRows < 1 {
		return nil, fmt.Errorf("no room for an image: %dx%d cells", maxCols, maxRows)
	}

	f, err := os.Open(path) //nolint:gosec // G304: path comes from the document being displayed
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}

	cols, rows := fit(src.Bounds().Dx(), src.Bounds().Dy(), maxCols, maxRows, cellW, cellH)
	dst := image.NewRGBA(image.Rect(0, 0, cols*cellW, rows*cellH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)

	return &Image{Cols: cols, Rows: rows, img: dst}, nil
}

// fit returns the largest cell box within the budget that preserves the
// image's aspect ratio.
func fit(w, h, maxCols, maxRows, cellW, cellH int) (cols, rows int) {
	if w <= 0 || h <= 0 {
		return 1, 1
	}
	// Cells the image would need at its natural size.
	natCols := float64(w) / float64(cellW)
	natRows := float64(h) / float64(cellH)

	scale := 1.0
	if natCols > float64(maxCols) {
		scale = float64(maxCols) / natCols
	}
	if s := float64(maxRows) / natRows; s < scale {
		scale = s
	}

	cols = int(natCols * scale)
	rows = int(natRows * scale)
	return max(1, min(cols, maxCols)), max(1, min(rows, maxRows))
}

// Encode renders the image for the given protocol.
//
// It returns exactly Rows lines. Callers can therefore account for the space
// an image occupies without knowing anything about the protocol in use.
func (im *Image) Encode(p Protocol, id int) ([]string, error) {
	switch p {
	case ProtoKitty:
		return im.kitty(id)
	case ProtoITerm2:
		return im.iterm2()
	case ProtoSixel:
		return im.sixel()
	default:
		return nil, fmt.Errorf("no image protocol available")
	}
}

// pngBytes encodes the scaled image as PNG.
func (im *Image) pngBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, im.img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// blankRows pads a single-line payload out to the image's full row count so
// callers always receive Rows lines.
func (im *Image) blankRows(first string) []string {
	out := make([]string, im.Rows)
	out[0] = first
	for i := 1; i < im.Rows; i++ {
		out[i] = ""
	}
	return out
}

// iterm2 emits the iTerm2 inline image escape.
//
// The terminal draws the bitmap at the cursor and advances past it, so the
// remaining rows are blank spacers reserving the vertical space.
func (im *Image) iterm2() ([]string, error) {
	data, err := im.pngBytes()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString("\x1b]1337;File=inline=1;preserveAspectRatio=1")
	b.WriteString(";width=" + strconv.Itoa(im.Cols))
	b.WriteString(";height=" + strconv.Itoa(im.Rows))
	b.WriteString(";size=" + strconv.Itoa(len(data)))
	b.WriteString(":")
	b.WriteString(base64.StdEncoding.EncodeToString(data))
	b.WriteString("\a")
	return im.blankRows(b.String()), nil
}
