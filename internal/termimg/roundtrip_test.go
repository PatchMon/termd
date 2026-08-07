package termimg

import (
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"testing"
)

// These tests decode the encoders' own output back into pixels. Neither
// protocol can be checked by eye from here, and a transposed axis or an
// off-by-one band offset would otherwise only show up as a garbled picture on
// someone else's screen.

// quadrants builds an image whose four quarters are pure colour-cube vertices,
// so dithering introduces no error and the decode can be compared exactly.
func quadrants(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cols := [4]color.RGBA{
		{R: 255, A: 255},                 // red
		{G: 255, A: 255},                 // green
		{B: 255, A: 255},                 // blue
		{R: 255, G: 255, B: 255, A: 255}, // white
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := 0
			if x >= w/2 {
				i |= 1
			}
			if y >= h/2 {
				i |= 2
			}
			img.Set(x, y, cols[i])
		}
	}
	return img
}

// decodeSixel parses the subset of sixel this package emits.
func decodeSixel(t *testing.T, s string) *image.RGBA {
	t.Helper()

	body, ok := strings.CutPrefix(s, "\x1bPq")
	if !ok {
		t.Fatalf("missing sixel introducer")
	}
	body, ok = strings.CutSuffix(body, "\x1b\\")
	if !ok {
		t.Fatalf("missing string terminator")
	}

	// Raster attributes: "Pan;Pad;Ph;Pv
	if !strings.HasPrefix(body, `"`) {
		t.Fatal("missing raster attributes")
	}
	end := strings.IndexAny(body[1:], "#")
	attrs := strings.Split(body[1:end+1], ";")
	if len(attrs) != 4 {
		t.Fatalf("raster attributes = %q", body[1:end+1])
	}
	w, _ := strconv.Atoi(attrs[2])
	h, _ := strconv.Atoi(attrs[3])
	if w <= 0 || h <= 0 {
		t.Fatalf("bad raster size %dx%d", w, h)
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	palette := map[int]color.RGBA{}

	data := body[end+1:]
	var cur int
	x, bandTop := 0, 0

	for i := 0; i < len(data); {
		switch c := data[i]; {
		case c == '#':
			j := i + 1
			for j < len(data) && data[j] >= '0' && data[j] <= '9' {
				j++
			}
			n, _ := strconv.Atoi(data[i+1 : j])
			if j < len(data) && data[j] == ';' {
				// Colour definition: #n;2;r;g;b in percent.
				k := j + 1
				for k < len(data) && (data[k] == ';' || (data[k] >= '0' && data[k] <= '9')) {
					k++
				}
				parts := strings.Split(data[j+1:k], ";")
				if len(parts) != 4 {
					t.Fatalf("colour definition %q", data[i:k])
				}
				r, _ := strconv.Atoi(parts[1])
				g, _ := strconv.Atoi(parts[2])
				b, _ := strconv.Atoi(parts[3])
				palette[n] = color.RGBA{
					R: uint8(r * 255 / 100), //nolint:gosec // percent
					G: uint8(g * 255 / 100), //nolint:gosec // percent
					B: uint8(b * 255 / 100), //nolint:gosec // percent
					A: 255,
				}
				i = k
				continue
			}
			cur = n
			x = 0
			i = j

		case c == '$':
			x = 0
			i++

		case c == '-':
			bandTop += 6
			x = 0
			i++

		case c == '!':
			j := i + 1
			for j < len(data) && data[j] >= '0' && data[j] <= '9' {
				j++
			}
			n, _ := strconv.Atoi(data[i+1 : j])
			if j >= len(data) {
				t.Fatal("run-length with no data byte")
			}
			mask := data[j] - 63
			for r := 0; r < n; r++ {
				paintSixel(img, palette[cur], x, bandTop, mask)
				x++
			}
			i = j + 1

		case c >= '?' && c <= '~':
			paintSixel(img, palette[cur], x, bandTop, c-63)
			x++
			i++

		default:
			t.Fatalf("unexpected byte %q at %d", c, i)
		}
	}
	return img
}

func paintSixel(img *image.RGBA, c color.RGBA, x, top int, mask byte) {
	for dy := 0; dy < 6; dy++ {
		if mask&(1<<uint(dy)) != 0 {
			if p := (image.Point{X: x, Y: top + dy}); p.In(img.Bounds()) {
				img.SetRGBA(x, top+dy, c)
			}
		}
	}
}

// A sixel bitmap must decode back to the picture that went in, at the right
// size and the right way up.
func TestSixelRoundTrip(t *testing.T) {
	const w, h = 48, 24
	src := quadrants(w, h)
	im := &Image{Cols: 6, Rows: 2, img: src}

	rows, err := im.sixel()
	if err != nil {
		t.Fatal(err)
	}
	got := decodeSixel(t, rows[0])

	if got.Bounds().Dx() != w || got.Bounds().Dy() != h {
		t.Fatalf("decoded %dx%d, want %dx%d",
			got.Bounds().Dx(), got.Bounds().Dy(), w, h)
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			wantR, wantG, wantB, _ := src.At(x, y).RGBA()
			gotR, gotG, gotB, _ := got.At(x, y).RGBA()
			if wantR>>8 != gotR>>8 || wantG>>8 != gotG>>8 || wantB>>8 != gotB>>8 {
				t.Fatalf("pixel (%d,%d) = (%d,%d,%d), want (%d,%d,%d)",
					x, y, gotR>>8, gotG>>8, gotB>>8, wantR>>8, wantG>>8, wantB>>8)
			}
		}
	}
}

// A height that is not a multiple of six must not spill into a phantom band.
func TestSixelHandlesPartialBand(t *testing.T) {
	const w, h = 12, 10 // 10 rows is one full band plus four
	src := quadrants(w, h)
	im := &Image{Cols: 2, Rows: 1, img: src}

	rows, err := im.sixel()
	if err != nil {
		t.Fatal(err)
	}
	got := decodeSixel(t, rows[0])

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			wr, wg, wb, _ := src.At(x, y).RGBA()
			gr, gg, gb, _ := got.At(x, y).RGBA()
			if wr>>8 != gr>>8 || wg>>8 != gg>>8 || wb>>8 != gb>>8 {
				t.Fatalf("pixel (%d,%d) differs in the partial band", x, y)
			}
		}
	}
}

// The chunked transmission must reassemble into exactly the PNG that was
// encoded, at the pixel size the cell box implies.
func TestKittyPayloadReassembles(t *testing.T) {
	const cols, rows, cellW, cellH = 7, 3, 8, 16
	src := quadrants(cols*cellW, rows*cellH)
	im := &Image{Cols: cols, Rows: rows, img: src}

	out, err := im.kitty(9)
	if err != nil {
		t.Fatal(err)
	}

	// Concatenate every chunk's payload: the text between ';' and the escape
	// terminator of each \x1b_G ... \x1b\\ sequence.
	var b strings.Builder
	rest := out[0]
	for {
		start := strings.Index(rest, "\x1b_G")
		if start < 0 {
			break
		}
		end := strings.Index(rest[start:], "\x1b\\")
		if end < 0 {
			t.Fatal("unterminated escape sequence")
		}
		seq := rest[start : start+end]
		semi := strings.Index(seq, ";")
		if semi < 0 {
			t.Fatalf("chunk has no payload separator: %.40q", seq)
		}
		b.WriteString(seq[semi+1:])
		rest = rest[start+end+2:]
	}

	raw, err := base64.StdEncoding.DecodeString(b.String())
	if err != nil {
		t.Fatalf("reassembled payload is not valid base64: %v", err)
	}
	decoded, err := png.Decode(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("reassembled payload is not a PNG: %v", err)
	}

	if got := decoded.Bounds(); got.Dx() != cols*cellW || got.Dy() != rows*cellH {
		t.Errorf("PNG is %dx%d px, want %dx%d",
			got.Dx(), got.Dy(), cols*cellW, rows*cellH)
	}
	// Spot-check a pixel from each quadrant survived the round trip.
	for _, p := range []struct {
		x, y int
		want color.RGBA
	}{
		{2, 2, color.RGBA{R: 255, A: 255}},
		{cols*cellW - 3, 2, color.RGBA{G: 255, A: 255}},
		{2, rows*cellH - 3, color.RGBA{B: 255, A: 255}},
	} {
		r, g, bl, _ := decoded.At(p.x, p.y).RGBA()
		if r>>8 != uint32(p.want.R) || g>>8 != uint32(p.want.G) || bl>>8 != uint32(p.want.B) {
			t.Errorf("pixel (%d,%d) = (%d,%d,%d), want (%d,%d,%d)",
				p.x, p.y, r>>8, g>>8, bl>>8, p.want.R, p.want.G, p.want.B)
		}
	}
}
