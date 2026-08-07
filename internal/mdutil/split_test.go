package mdutil

import (
	"strings"
	"testing"
)

func TestSplitByHeadings(t *testing.T) {
	src := `# One

body

## Two

more

` + "```\n# not a heading\n```" + `

# Three
tail
`
	secs := SplitByHeadings(src)
	if len(secs) != 3 {
		t.Fatalf("want 3 sections, got %d: %#v", len(secs), titles(secs))
	}
	if secs[0].Title != "One" || secs[0].Level != 1 {
		t.Errorf("section 0: %+v", secs[0])
	}
	if secs[1].Title != "Two" || secs[1].Level != 2 {
		t.Errorf("section 1: %+v", secs[1])
	}
	if secs[2].Title != "Three" || secs[2].Level != 1 {
		t.Errorf("section 2: %+v", secs[2])
	}
	if !strings.Contains(secs[1].Source, "not a heading") || !strings.Contains(secs[2].Source, "# Three") {
		t.Error("expected fenced # inside section 1 and real heading in section 2")
	}
}

func TestSplitPreamble(t *testing.T) {
	secs := SplitByHeadings("Hello\n\n# A\n\nb")
	if len(secs) != 2 {
		t.Fatalf("got %d sections", len(secs))
	}
	if secs[0].Level != 0 || secs[0].Title != "Beginning" {
		t.Errorf("preamble: %+v", secs[0])
	}
}

func titles(s []Section) []string {
	var o []string
	for _, x := range s {
		o = append(o, x.Title)
	}
	return o
}
