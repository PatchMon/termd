//go:build unix

package termimg

import (
	"os"

	"golang.org/x/sys/unix"
)

// queryCellSize asks the kernel for the window size in pixels as well as
// cells, which is the only portable way to learn how large a cell is.
func queryCellSize() (w, h int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws == nil {
		return 0, 0
	}
	if ws.Xpixel == 0 || ws.Ypixel == 0 || ws.Col == 0 || ws.Row == 0 {
		return 0, 0
	}
	return int(ws.Xpixel) / int(ws.Col), int(ws.Ypixel) / int(ws.Row)
}
