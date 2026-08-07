package ui

import (
	"strings"
	"testing"

	"github.com/PatchMon/termd/internal/render"
)

// clipModel builds a model with a hand-placed image so clipping can be tested
// without depending on a real image or terminal protocol.
func clipModel(t *testing.T, im render.ImageRef) (*model, []string) {
	// Every case uses the same window; what varies is where the image sits.
	const (
		yOffset = 10
		height  = 20
	)
	t.Helper()
	// The viewport clamps its offset against the content length, so the
	// document has to be long enough for the requested scroll position.
	m := newTestModel("# Doc\n\n"+strings.Repeat("Line of text.\n\n", 60), 100, height+2)
	m.doc.Images = []render.ImageRef{im}
	m.vp.Height = height
	m.vp.SetYOffset(yOffset)
	if m.vp.YOffset != yOffset {
		t.Fatalf("viewport offset is %d, want %d — fixture too short", m.vp.YOffset, yOffset)
	}

	visible := make([]string, height)
	for i := range visible {
		visible[i] = "IMG"
	}
	return m, visible
}

// An anchored image that is fully on screen is left alone; the terminal can
// safely paint it.
func TestClipKeepsFullyVisibleAnchoredImage(t *testing.T) {
	im := render.ImageRef{Line: 12, Rows: 4, Anchored: true}
	m, visible := clipModel(t, im)

	m.clipAnchoredImages(visible)

	for i := 2; i < 6; i++ {
		if visible[i] != "IMG" {
			t.Errorf("row %d was blanked though the image is fully visible", i)
		}
	}
}

// A bitmap drawn at the cursor cannot be clipped by the terminal, so a block
// running past the bottom of the pane would paint over the status bar.
func TestClipBlanksImageRunningPastBottom(t *testing.T) {
	// Window covers document rows 10..29; the block spans 26..31, so its last
	// two rows fall past the bottom of the pane.
	im := render.ImageRef{Line: 26, Rows: 6, Anchored: true}
	m, visible := clipModel(t, im)

	m.clipAnchoredImages(visible)

	for _, i := range []int{16, 17, 18, 19} {
		if visible[i] != "" {
			t.Errorf("row %d should be blanked, got %q", i, visible[i])
		}
	}
	if visible[15] != "IMG" {
		t.Error("row above the image was blanked")
	}
}

func TestClipBlanksImageScrolledOffTop(t *testing.T) {
	im := render.ImageRef{Line: 8, Rows: 6, Anchored: true}
	m, visible := clipModel(t, im)

	m.clipAnchoredImages(visible)

	// Rows 10..13 remain visible as rows 0..3 but the block started above.
	for i := 0; i < 4; i++ {
		if visible[i] != "" {
			t.Errorf("row %d should be blanked, got %q", i, visible[i])
		}
	}
	if visible[4] != "IMG" {
		t.Error("row below the image was blanked")
	}
}

// Kitty placeholders are ordinary text cells, so the terminal clips them and
// no suppression is needed or wanted.
func TestClipLeavesCellBasedImagesAlone(t *testing.T) {
	im := render.ImageRef{Line: 18, Rows: 6, Anchored: false}
	m, visible := clipModel(t, im)

	m.clipAnchoredImages(visible)

	for i, v := range visible {
		if v != "IMG" {
			t.Errorf("row %d was blanked for a cell-based image", i)
		}
	}
}

func TestClipHandlesNoImages(t *testing.T) {
	m := newTestModel("# Doc\n\nbody", 100, 20)
	visible := []string{"a", "b", "c"}
	m.clipAnchoredImages(visible)
	if strings.Join(visible, "") != "abc" {
		t.Errorf("content changed with no images present: %v", visible)
	}
}
