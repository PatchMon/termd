//go:build !unix

package termimg

// queryCellSize has no implementation on these platforms.
//
// Windows consoles report their size in cells only, with no pixel geometry to
// derive a cell size from, so the caller's conventional fallback is used. This
// costs little in practice: the Windows console does not implement the Kitty
// protocol either, so images fall back to the text callout regardless.
func queryCellSize() (w, h int) {
	return 0, 0
}
