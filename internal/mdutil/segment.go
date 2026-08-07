package mdutil

import (
	"strings"
)

// BlockKind identifies how a segment of markdown should be rendered.
type BlockKind int

const (
	// BlockMarkdown is prose handed to glamour unchanged.
	BlockMarkdown BlockKind = iota
	// BlockCode is a fenced code block rendered with our own frame.
	BlockCode
	// BlockTable is a GFM pipe table rendered with our own box drawing.
	BlockTable
	// BlockAlert is a GFM alert blockquote rendered as a callout.
	BlockAlert
	// BlockImage is an image alone on its own line, rendered as a callout.
	BlockImage
)

// Block is one run of a document that shares a rendering strategy.
type Block struct {
	Kind BlockKind

	// Text is the markdown source for BlockMarkdown, or the code body
	// (without fence lines) for BlockCode.
	Text string

	// Lang is the info string of a BlockCode fence; may be empty.
	Lang string

	// Table is populated for BlockTable.
	Table *Table

	// Alert is populated for BlockAlert.
	Alert *Alert

	// Image is populated for BlockImage.
	Image *Image
}

// Align is a GFM table column alignment, taken from the delimiter row.
type Align int

const (
	// AlignDefault leaves the column to the renderer's default (left).
	AlignDefault Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Table is a parsed GFM pipe table.
type Table struct {
	Headers []string
	Rows    [][]string
	Aligns  []Align
}

// Alert is a GFM alert blockquote, e.g. "> [!WARNING]".
type Alert struct {
	// Kind is the upper-case alert name: NOTE, TIP, IMPORTANT, WARNING, CAUTION.
	Kind string
	// Body is the quote content with the "> " markers stripped.
	Body string
}

// alertKinds is the set GitHub recognises. Anything else stays a blockquote.
var alertKinds = map[string]bool{
	"NOTE":      true,
	"TIP":       true,
	"IMPORTANT": true,
	"WARNING":   true,
	"CAUTION":   true,
}

// Segment splits markdown into typed blocks so that tables, fenced code and
// alerts can be rendered directly instead of going through glamour, which
// stretches tables to the full pane width and gives code blocks no frame.
//
// Detection is fence-aware: pipes and alert markers inside a code block are
// left alone.
func Segment(src string) []Block {
	lines := strings.Split(src, "\n")
	var blocks []Block
	var prose []string

	flushProse := func() {
		if len(prose) == 0 {
			return
		}
		text := strings.Trim(strings.Join(prose, "\n"), "\n")
		prose = prose[:0]
		if strings.TrimSpace(text) != "" {
			blocks = append(blocks, Block{Kind: BlockMarkdown, Text: text})
		}
	}

	for i := 0; i < len(lines); {
		line := lines[i]

		// Fenced code block.
		if fence, indent, lang, ok := openingFence(line); ok {
			body, next := scanFence(lines, i+1, fence, indent)
			flushProse()
			blocks = append(blocks, Block{Kind: BlockCode, Text: body, Lang: lang})
			i = next
			continue
		}

		// GFM alert: a blockquote whose first line is "> [!KIND]".
		if kind, ok := alertMarker(line); ok {
			body, next := scanQuote(lines, i+1)
			flushProse()
			blocks = append(blocks, Block{Kind: BlockAlert, Alert: &Alert{Kind: kind, Body: body}})
			i = next
			continue
		}

		// GFM pipe table: a header row followed by a delimiter row.
		if tbl, next, ok := scanTable(lines, i); ok {
			flushProse()
			blocks = append(blocks, Block{Kind: BlockTable, Table: tbl})
			i = next
			continue
		}

		// An image alone on its own line reads as a block, not as prose.
		if img, ok := parseStandaloneImage(line); ok {
			flushProse()
			blocks = append(blocks, Block{Kind: BlockImage, Image: &img})
			i++
			continue
		}

		prose = append(prose, line)
		i++
	}

	flushProse()
	return blocks
}

// openingFence reports whether line opens a fenced code block, returning the
// fence run itself (so the closer can be matched), its indentation, and the
// language from the info string.
func openingFence(line string) (fence string, indent int, lang string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	indent = len(line) - len(trimmed)
	if indent > 3 { // 4+ spaces is an indented code block, not a fence
		return "", 0, "", false
	}

	var ch byte
	switch {
	case strings.HasPrefix(trimmed, "```"):
		ch = '`'
	case strings.HasPrefix(trimmed, "~~~"):
		ch = '~'
	default:
		return "", 0, "", false
	}

	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	info := strings.TrimSpace(trimmed[n:])
	// A backtick fence's info string may not contain a backtick.
	if ch == '`' && strings.Contains(info, "`") {
		return "", 0, "", false
	}
	// Only the first word is the language; the rest is metadata.
	if sp := strings.IndexAny(info, " \t"); sp >= 0 {
		info = info[:sp]
	}
	return strings.Repeat(string(ch), n), indent, info, true
}

// scanFence collects a code body from start until the matching closing fence,
// returning the body and the index just past the close. An unterminated fence
// runs to end of input, matching how CommonMark treats it.
func scanFence(lines []string, start int, fence string, indent int) (body string, next int) {
	var out []string
	for i := start; i < len(lines); i++ {
		if isClosingFence(lines[i], fence) {
			return strings.Join(out, "\n"), i + 1
		}
		out = append(out, stripIndent(lines[i], indent))
	}
	return strings.Join(out, "\n"), len(lines)
}

// isClosingFence reports whether line closes a fence opened with fence: the
// same character, at least as long, and carrying no info string.
func isClosingFence(line, fence string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	ch := fence[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < len(fence) {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
}

// stripIndent removes up to n leading spaces, preserving deeper indentation
// that is part of the code itself.
func stripIndent(line string, n int) string {
	for i := 0; i < n; i++ {
		if !strings.HasPrefix(line, " ") {
			break
		}
		line = line[1:]
	}
	return line
}

// alertMarker reports whether line opens a GFM alert blockquote.
func alertMarker(line string) (kind string, ok bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, ">") {
		return "", false
	}
	t = strings.TrimSpace(strings.TrimPrefix(t, ">"))
	if !strings.HasPrefix(t, "[!") {
		return "", false
	}
	end := strings.Index(t, "]")
	if end < 0 {
		return "", false
	}
	name := strings.ToUpper(strings.TrimSpace(t[2:end]))
	if !alertKinds[name] {
		return "", false
	}
	// Anything after the marker on the same line is not part of the syntax.
	if strings.TrimSpace(t[end+1:]) != "" {
		return "", false
	}
	return name, true
}

// scanQuote collects the remainder of a blockquote from start, stripping the
// "> " markers, and returns the index of the first line past it.
func scanQuote(lines []string, start int) (body string, next int) {
	var out []string
	i := start
	for ; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(t, ">") {
			break
		}
		content := strings.TrimPrefix(t, ">")
		out = append(out, strings.TrimPrefix(content, " "))
	}
	return strings.Trim(strings.Join(out, "\n"), "\n"), i
}

// scanTable reports whether a GFM pipe table starts at lines[i], returning the
// parsed table and the index just past its last row.
//
// GFM requires a header row, then a delimiter row whose cell count matches.
func scanTable(lines []string, i int) (*Table, int, bool) {
	if i+1 >= len(lines) {
		return nil, 0, false
	}
	header := lines[i]
	delim := lines[i+1]
	if !strings.Contains(header, "|") || strings.TrimSpace(header) == "" {
		return nil, 0, false
	}
	// A table cannot be indented into a code block.
	if len(header)-len(strings.TrimLeft(header, " ")) > 3 {
		return nil, 0, false
	}

	aligns, ok := parseDelimiterRow(delim)
	if !ok {
		return nil, 0, false
	}
	headers := splitRow(header)
	if len(headers) != len(aligns) {
		return nil, 0, false
	}

	tbl := &Table{Headers: headers, Aligns: aligns}
	j := i + 2
	for ; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "" || !strings.Contains(t, "|") {
			break
		}
		cells := splitRow(lines[j])
		// GFM pads short rows and drops overflow.
		for len(cells) < len(headers) {
			cells = append(cells, "")
		}
		tbl.Rows = append(tbl.Rows, cells[:len(headers)])
	}
	return tbl, j, true
}

// parseDelimiterRow parses a row such as "|:---|---:|:--:|" into alignments.
func parseDelimiterRow(line string) ([]Align, bool) {
	t := strings.TrimSpace(line)
	if t == "" || !strings.Contains(t, "-") {
		return nil, false
	}
	cells := splitRow(line)
	if len(cells) == 0 {
		return nil, false
	}
	aligns := make([]Align, 0, len(cells))
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" {
			return nil, false
		}
		left := strings.HasPrefix(c, ":")
		right := strings.HasSuffix(c, ":")
		dashes := strings.Trim(c, ":")
		if dashes == "" || strings.Trim(dashes, "-") != "" {
			return nil, false
		}
		switch {
		case left && right:
			aligns = append(aligns, AlignCenter)
		case right:
			aligns = append(aligns, AlignRight)
		case left:
			aligns = append(aligns, AlignLeft)
		default:
			aligns = append(aligns, AlignDefault)
		}
	}
	return aligns, true
}

// splitRow splits a table row on unescaped pipes, dropping the optional
// leading and trailing delimiters.
func splitRow(line string) []string {
	t := strings.TrimSpace(line)
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '\\':
			// An escaped pipe is literal content; anything else keeps its backslash.
			if i+1 < len(t) && t[i+1] == '|' {
				cur.WriteByte('|')
				i++
				continue
			}
			cur.WriteByte(t[i])
		case '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(t[i])
		}
	}
	cells = append(cells, strings.TrimSpace(cur.String()))

	// Drop the empty cells produced by leading/trailing pipes.
	if len(cells) > 0 && strings.HasPrefix(t, "|") {
		cells = cells[1:]
	}
	if len(cells) > 0 && strings.HasSuffix(t, "|") && !strings.HasSuffix(t, `\|`) {
		cells = cells[:len(cells)-1]
	}
	return cells
}

// FrontMatter is document metadata parsed from a leading YAML block.
type FrontMatter struct {
	// Pairs holds top-level scalar keys in document order. Nested structures
	// are skipped: this is for display, not for round-tripping YAML.
	Pairs [][2]string
}

// SplitFrontMatter separates a leading "---" delimited YAML block from the
// document body. Documents without front matter come back unchanged.
func SplitFrontMatter(src string) (*FrontMatter, string) {
	// Tolerate a UTF-8 BOM and leading blank lines before the opening fence.
	trimmed := strings.TrimPrefix(src, "\uFEFF")
	if !strings.HasPrefix(trimmed, "---") {
		return nil, src
	}
	lines := strings.Split(trimmed, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return nil, src
	}

	end := -1
	for i := 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "---" || t == "..." {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, src
	}

	fm := &FrontMatter{}
	for _, line := range lines[1:end] {
		// Only top-level scalars; indented lines belong to nested structures.
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") ||
			strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if val == "" {
			continue
		}
		val = strings.Trim(val, `"'`)
		fm.Pairs = append(fm.Pairs, [2]string{key, val})
	}

	body := strings.Join(lines[end+1:], "\n")
	return fm, strings.TrimLeft(body, "\n")
}
