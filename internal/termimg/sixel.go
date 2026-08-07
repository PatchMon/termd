package termimg

import (
	"image"
	"strconv"
	"strings"
)

// Sixel encoding uses a fixed 6x6x6 colour cube. A 216-entry palette fits
// comfortably inside the 256 colour registers every sixel implementation
// provides, and being fixed means no quantisation pass and no per-image
// palette to transmit. Error diffusion recovers most of the fidelity a
// generated palette would have bought.
const cubeSide = 6

// sixel encodes the image as a sixel bitmap.
//
// Like iTerm2 this draws at the cursor, so the payload occupies the first row
// and the rest are blank spacers holding the vertical space.
func (im *Image) sixel() ([]string, error) {
	rgba := toNRGBA(im.img)
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()

	indexed := dither(rgba, w, h)

	var b strings.Builder
	// Enter sixel mode: P1;0;0q with 1:1 aspect ratio.
	b.WriteString("\x1bPq")
	b.WriteString("\"1;1;" + strconv.Itoa(w) + ";" + strconv.Itoa(h))
	writePalette(&b)

	// Sixels encode six vertical pixels per character, so the image is walked
	// in bands of six rows.
	band := make([]byte, w)
	for top := 0; top < h; top += 6 {
		first := true
		for c := 0; c < cubeSide*cubeSide*cubeSide; c++ {
			// Build this colour's mask for the band, skipping colours absent
			// from it — the common case, and what keeps the output compact.
			any := false
			for x := 0; x < w; x++ {
				var bits byte
				for dy := 0; dy < 6 && top+dy < h; dy++ {
					if indexed[(top+dy)*w+x] == uint8(c) { //nolint:gosec // c < 216
						bits |= 1 << uint(dy)
					}
				}
				band[x] = bits
				if bits != 0 {
					any = true
				}
			}
			if !any {
				continue
			}
			if !first {
				b.WriteString("$") // carriage return within the band
			}
			first = false
			b.WriteString("#" + strconv.Itoa(c))
			writeBandRLE(&b, band)
		}
		b.WriteString("-") // advance to the next band
	}
	b.WriteString("\x1b\\")

	return im.blankRows(b.String()), nil
}

// writePalette emits the fixed colour cube as sixel colour registers.
func writePalette(b *strings.Builder) {
	for i := 0; i < cubeSide*cubeSide*cubeSide; i++ {
		r, g, bl := cubeComponents(i)
		// Sixel colour registers are specified in percent, not 0-255.
		b.WriteString("#" + strconv.Itoa(i) + ";2;" +
			strconv.Itoa(r*100/255) + ";" +
			strconv.Itoa(g*100/255) + ";" +
			strconv.Itoa(bl*100/255))
	}
}

// cubeComponents returns the 8-bit RGB for a palette index.
func cubeComponents(i int) (r, g, b int) {
	step := 255 / (cubeSide - 1)
	r = (i / (cubeSide * cubeSide)) % cubeSide * step
	g = (i / cubeSide) % cubeSide * step
	b = i % cubeSide * step
	return r, g, b
}

// cubeIndex maps an 8-bit RGB triple onto the nearest cube entry.
func cubeIndex(r, g, b int) int {
	q := func(v int) int {
		i := (v*(cubeSide-1) + 127) / 255
		return min(max(i, 0), cubeSide-1)
	}
	return q(r)*cubeSide*cubeSide + q(g)*cubeSide + q(b)
}

// writeBandRLE writes one colour's band, run-length encoding repeats.
func writeBandRLE(b *strings.Builder, band []byte) {
	i := 0
	for i < len(band) {
		v := band[i]
		n := 1
		for i+n < len(band) && band[i+n] == v {
			n++
		}
		ch := string(rune(v + 63)) // sixel data starts at '?'
		// The escape for a run costs four characters, so only use it when it
		// actually saves space.
		if n > 3 {
			b.WriteString("!" + strconv.Itoa(n) + ch)
		} else {
			b.WriteString(strings.Repeat(ch, n))
		}
		i += n
	}
}

// dither maps the image onto the palette with Floyd-Steinberg error diffusion,
// which keeps gradients and anti-aliased text from banding on a fixed palette.
func dither(src *image.NRGBA, w, h int) []uint8 {
	out := make([]uint8, w*h)
	// Errors are carried in a float buffer so they can go negative.
	errR := make([]float32, w*h)
	errG := make([]float32, w*h)
	errB := make([]float32, w*h)

	clamp := func(v float32) int {
		return min(max(int(v+0.5), 0), 255)
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			p := src.PixOffset(src.Bounds().Min.X+x, src.Bounds().Min.Y+y)

			r := clamp(float32(src.Pix[p]) + errR[i])
			g := clamp(float32(src.Pix[p+1]) + errG[i])
			b := clamp(float32(src.Pix[p+2]) + errB[i])

			idx := cubeIndex(r, g, b)
			out[i] = uint8(idx) //nolint:gosec // idx < 216

			pr, pg, pb := cubeComponents(idx)
			de := [3]float32{float32(r - pr), float32(g - pg), float32(b - pb)}

			// Standard Floyd-Steinberg weights: 7/16 right, 3/16 below-left,
			// 5/16 below, 1/16 below-right.
			spread := func(dx, dy int, f float32) {
				nx, ny := x+dx, y+dy
				if nx < 0 || nx >= w || ny >= h {
					return
				}
				j := ny*w + nx
				errR[j] += de[0] * f
				errG[j] += de[1] * f
				errB[j] += de[2] * f
			}
			spread(1, 0, 7.0/16)
			spread(-1, 1, 3.0/16)
			spread(0, 1, 5.0/16)
			spread(1, 1, 1.0/16)
		}
	}
	return out
}

// toNRGBA converts any image to NRGBA over an opaque background, so that
// transparent pixels do not dither toward black.
func toNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			// Composite onto white; most documents are read on light or dark
			// backgrounds where white is the safer assumption for artwork.
			const bg = 0xFFFF
			ia := 0xFFFF - a
			nr := (r*0xFFFF + bg*ia) / 0xFFFF
			ng := (g*0xFFFF + bg*ia) / 0xFFFF
			nb := (bl*0xFFFF + bg*ia) / 0xFFFF

			i := dst.PixOffset(x, y)
			dst.Pix[i] = uint8(nr >> 8)   //nolint:gosec // narrowed from 16-bit
			dst.Pix[i+1] = uint8(ng >> 8) //nolint:gosec // narrowed from 16-bit
			dst.Pix[i+2] = uint8(nb >> 8) //nolint:gosec // narrowed from 16-bit
			dst.Pix[i+3] = 0xFF
		}
	}
	return dst
}
