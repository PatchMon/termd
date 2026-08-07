package mdutil

import (
	"path/filepath"
	"regexp"
	"strings"
)

// imageRe matches a markdown image node.
var imageRe = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)]+)\)$`)

// Image is a standalone image reference: one that sits alone on its own line
// and so reads as a block rather than as part of a sentence.
type Image struct {
	// Alt is the alt text, empty when the source gave none.
	Alt string
	// Dest is the destination exactly as written in the document.
	Dest string
	// Remote reports whether Dest is a URL rather than a filesystem path.
	Remote bool
}

// Resolve returns the image's path made absolute against docDir. Remote
// destinations come back unchanged.
func (im Image) Resolve(docDir string) string {
	if im.Remote || docDir == "" || im.Dest == "" {
		return im.Dest
	}
	if filepath.IsAbs(im.Dest) {
		return filepath.Clean(im.Dest)
	}
	return filepath.Clean(filepath.Join(docDir, im.Dest))
}

// parseStandaloneImage reports whether line consists solely of one image.
//
// Images embedded in a sentence stay with the prose so they keep their place
// in the text; only a line that is entirely an image becomes its own block.
// A line carrying several images — a row of badges, say — is left to the
// prose renderer rather than being collapsed into a single callout.
func parseStandaloneImage(line string) (Image, bool) {
	t := strings.TrimSpace(line)
	m := imageRe.FindStringSubmatch(t)
	if m == nil {
		return Image{}, false
	}
	dest := strings.TrimSpace(m[2])
	// Drop a title: ![alt](src "title").
	if i := strings.IndexAny(dest, ` "'`); i >= 0 {
		dest = strings.TrimSpace(dest[:i])
	}
	if dest == "" {
		return Image{}, false
	}
	return Image{
		Alt:    strings.TrimSpace(m[1]),
		Dest:   dest,
		Remote: isRemote(dest),
	}, true
}

func isRemote(s string) bool {
	low := strings.ToLower(s)
	return strings.HasPrefix(low, "http://") ||
		strings.HasPrefix(low, "https://") ||
		strings.HasPrefix(low, "data:")
}
