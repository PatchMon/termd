package mdutil

import (
	"path/filepath"
	"testing"
)

func TestParseStandaloneImage(t *testing.T) {
	tests := []struct {
		name           string
		line           string
		wantOK         bool
		wantAlt, wantD string
		wantRemote     bool
	}{
		{"local", "![alt text](./pic.png)", true, "alt text", "./pic.png", false},
		{"remote", "![Gopher](https://go.dev/g.png)", true, "Gopher", "https://go.dev/g.png", true},
		{"indented", "   ![a](b.png)   ", true, "a", "b.png", false},
		{"no alt", "![](x.png)", true, "", "x.png", false},
		{"with title", `![a](x.png "A title")`, true, "a", "x.png", false},
		{"inline in prose", "See ![alt](./pic.png) here.", false, "", "", false},
		{"two on one line", "![a](1.png) ![b](2.png)", false, "", "", false},
		{"plain link", "[a](b.png)", false, "", "", false},
		{"empty dest", "![a]()", false, "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, ok := parseStandaloneImage(tt.line)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if img.Alt != tt.wantAlt {
				t.Errorf("alt = %q, want %q", img.Alt, tt.wantAlt)
			}
			if img.Dest != tt.wantD {
				t.Errorf("dest = %q, want %q", img.Dest, tt.wantD)
			}
			if img.Remote != tt.wantRemote {
				t.Errorf("remote = %v, want %v", img.Remote, tt.wantRemote)
			}
		})
	}
}

// Resolve produces filesystem paths, so its results carry the host's separator
// and its notion of "absolute". Expectations are built with filepath rather
// than written as POSIX literals, which fail on Windows.
func TestImageResolve(t *testing.T) {
	docDir := t.TempDir()

	local := Image{Dest: "./shots/demo.png"}
	want := filepath.Join(docDir, "shots", "demo.png")
	if got := local.Resolve(docDir); got != want {
		t.Errorf("Resolve = %q, want %q", got, want)
	}

	absPath := filepath.Join(docDir, "x.png")
	abs := Image{Dest: absPath}
	if got := abs.Resolve(docDir); got != absPath {
		t.Errorf("absolute path was rewritten to %q", got)
	}

	remote := Image{Dest: "https://example.com/x.png", Remote: true}
	if got := remote.Resolve(docDir); got != "https://example.com/x.png" {
		t.Errorf("remote URL was rewritten to %q", got)
	}
}

// A standalone image becomes its own block; one inside a sentence stays with
// the prose so it keeps its position in the text.
func TestSegmentDetectsStandaloneImages(t *testing.T) {
	blocks := Segment("Intro.\n\n![shot](./a.png)\n\nSee ![inline](./b.png) here.")

	if len(blocks) != 3 {
		t.Fatalf("got %d blocks, want 3", len(blocks))
	}
	if blocks[1].Kind != BlockImage {
		t.Errorf("block 1 kind = %v, want BlockImage", blocks[1].Kind)
	}
	if blocks[1].Image.Dest != "./a.png" {
		t.Errorf("dest = %q", blocks[1].Image.Dest)
	}
	if blocks[2].Kind != BlockMarkdown {
		t.Errorf("inline image should stay prose, got kind %v", blocks[2].Kind)
	}
}
