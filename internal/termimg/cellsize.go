package termimg

// CellSize reports the pixel size of one terminal cell.
//
// Without it an image cannot be given the right aspect ratio: the cell budget
// is in columns and rows, but the image's proportions are in pixels, and cells
// are roughly twice as tall as they are wide.
//
// Only unix-like systems can be asked, via the TIOCGWINSZ ioctl, and even
// there many terminals leave the pixel fields zero. Every platform therefore
// has a conventional fallback, which costs nothing worse than an image whose
// proportions are slightly off.
func CellSize() (w, h int) {
	w, h = queryCellSize()
	if w <= 0 || h <= 0 {
		return defaultCellW, defaultCellH
	}
	return w, h
}
