package mdutil

import (
	"strings"
	"unicode/utf8"
)

// Section is one slice of the original markdown, split at ATX headings.
type Section struct {
	// Title is sidebar text; Level is 0 for preamble, else 1–6.
	Title string
	Level int
	// Source is the markdown fragment for this section (including its heading line when applicable).
	Source string
}

var headingLine = func(line string) (level int, title string, ok bool) {
	s := strings.TrimRight(line, "\r")
	if !strings.HasPrefix(s, "#") {
		return 0, "", false
	}
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n > 6 || n == 0 {
		return 0, "", false
	}
	if n >= len(s) || s[n] != ' ' {
		return 0, "", false
	}
	title = strings.TrimSpace(s[n+1:])
	if title == "" {
		return 0, "", false
	}
	return n, title, true
}

// SplitByHeadings splits markdown into sections at ATX headings, ignoring
// '#' sequences inside fenced code blocks.
func SplitByHeadings(src string) []Section {
	lines := strings.Split(src, "\n")
	var out []Section
	var cur []string
	inFence := false

	flush := func() {
		if len(cur) == 0 {
			return
		}
		block := strings.Join(cur, "\n")
		block = strings.TrimSpace(block)
		cur = cur[:0]
		if block == "" {
			return
		}
		first := strings.Split(block, "\n")[0]
		lv, tit, ok := headingLine(first)
		if !ok {
			out = append(out, Section{Title: truncateSidebar("Beginning", 40), Level: 0, Source: block})
			return
		}
		out = append(out, Section{Title: truncateSidebar(tit, 40), Level: lv, Source: block})
	}

	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			cur = append(cur, line)
			continue
		}
		if !inFence {
			if _, _, ok := headingLine(line); ok {
				flush()
				cur = append(cur, line)
				continue
			}
		}
		cur = append(cur, line)
	}
	flush()

	if len(out) == 0 {
		t := strings.TrimSpace(src)
		if t == "" {
			return []Section{{Title: "Empty", Level: 0, Source: ""}}
		}
		return []Section{{Title: "Beginning", Level: 0, Source: t}}
	}
	return out
}

func truncateSidebar(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
