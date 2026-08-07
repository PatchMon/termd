---
title: termd feature demo
author: PatchMon
version: 1.0.0
status: draft
theme: dark
---

# termd Feature Demo

Everything `termd` renders, in one document. The headings on the left are the
outline — press `j` / `k` to move through them, `Enter` to jump. This paragraph
is **bold**, *italic*, ***bold italic***, ~~struck through~~, `inline code`,
and a [link to the repo](https://github.com/PatchMon/termd), all at once.

![termd banner](./assets/banner.png)

That banner above is a local PNG. In iTerm2 it should appear as a real image;
in a terminal without a graphics protocol it collapses to a one-line callout
with the path. Press `o` while it is on screen to open it in Preview.

## Alerts

All five GitHub alert kinds are recognised. Anything else stays a blockquote.

> [!NOTE]
> Useful information a reader should notice even when skimming. Alerts render
> with their own callout frame rather than going through the prose renderer.

> [!TIP]
> Set `TERMD_IMAGES=iterm2` when you are over SSH — the outer terminal's
> identity does not reach the remote shell, so detection has nothing to work
> from.

> [!IMPORTANT]
> Only the Kitty protocol integrates with scrolling. iTerm2 and sixel draw a
> bitmap at the cursor, so `termd` hides those images until the whole block
> fits on screen.

> [!WARNING]
> Remote images are never fetched while rendering. A `https://` image always
> falls back to a callout, no matter what your terminal supports.

> [!CAUTION]
> The legacy Windows console host renders box drawing poorly. Use Windows
> Terminal.

## Tables

### Basic

| Feature | Status | Notes |
| --- | --- | --- |
| Heading outline | Done | ATX headings split into nav |
| Fenced code | Done | Syntax highlighting via Chroma |
| Tables | Done | GFM table extension |
| Images | Partial | Inline where the terminal can |

### Column alignment

Left, centre and right, taken from the delimiter row.

| Package | Size | Downloads | Ratio |
| :--- | ---: | :---: | ---: |
| termd | 4.2 MB | 12,480 | 99.1% |
| glamour | 1.1 MB | 894,201 | 97.4% |
| chroma | 2.8 MB | 3,102,884 | 98.8% |

### Inline formatting in cells

Emphasis, code spans, links, emoji and escaped pipes all work inside a cell.

| Input | Renders as | Note |
| --- | --- | --- |
| `**bold**` | **bold** | weight only |
| `*italic*` | *italic* | slant |
| `~~struck~~` | ~~struck~~ | faint and struck |
| `` `code` `` | `code` | pill background |
| `[label](url)` | [label](https://pkg.go.dev) | OSC 8 where supported |
| `:rocket:` | :rocket: :tada: :sparkles: | shortcode expansion |
| `a \| b` | a \| b | escaped pipe stays literal |

### Wide characters

Column widths are measured in display cells, not bytes.

| Locale | Greeting | Script | Mark |
| --- | --- | --- | --- |
| Japanese | こんにちは世界 | Kana | :books: |
| Korean | 안녕하세요 | Hangul | :pencil: |
| Arabic | مرحبا بالعالم | Arabic | :scroll: |
| English | Hello, world | Latin | :rocket: |

## Code Blocks

### Go

```go
package main

import (
	"fmt"
	"os"
)

// Segment splits markdown into typed blocks. The comment below is deliberate:
// # This is not a heading, and | this | is | not | a | table |
// > [!NOTE] and this is not an alert.
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: termd <file.md>")
		os.Exit(2)
	}
	fmt.Printf("reading %q\n", os.Args[1])
}
```

### Shell

```sh
curl -fsSL https://raw.githubusercontent.com/PatchMon/termd/main/install.sh | sh
TERMD_THEME=light TERMD_IMAGES=iterm2 termd demo.md
```

### JSON

```json
{
  "name": "termd",
  "version": "1.0.0",
  "images": ["kitty", "iterm2", "sixel"],
  "hyperlinks": true,
  "maxImageRows": 20
}
```

### SQL

```sql
SELECT host.name, COUNT(p.id) AS pending
FROM hosts host
LEFT JOIN patches p ON p.host_id = host.id AND p.applied_at IS NULL
GROUP BY host.name
HAVING COUNT(p.id) > 0
ORDER BY pending DESC
LIMIT 20;
```

### No language

A fence with no info string gets the frame but no highlighting.

```
$ termd -v
termd v1.0.0 (darwin/arm64)
  built  2026-08-07
  commit 0e20c1f
```

### Tilde fence

~~~python
def sections(src: str) -> list[str]:
    """Split on ATX headings."""
    return [s for s in src.split("\n#") if s.strip()]
~~~

### Long lines

Content wider than the pane is clipped by the frame rather than reflowed, so
the code stays readable as code.

```js
const veryLongLine = { protocol: "kitty", terminals: ["kitty", "ghostty", "wezterm", "konsole"], scrollsCorrectly: true, notes: "draws into ordinary text cells" };
```

Press `c` with a code block on screen to copy it to the clipboard.

## Lists

### Unordered and nested

- First item with **bold** text
- Second item with *italic* text
- Nested three deep:
  - Sub-item A
  - Sub-item B
    - Deep nested with `code`
    - Another deep item
- Back to the top level

### Ordered

1. Install Go 1.26 or newer
2. Clone the repository
3. Run `make build`
4. Run `./termd demo.md`

### Task list

- [x] Parse markdown into sections
- [x] Outline navigation in the left pane
- [x] Kitty, iTerm2 and sixel image protocols
- [x] Live reload on save
- [ ] Stdin pipe support
- [ ] Export to HTML

## Blockquotes

> An ordinary blockquote. It gets a left rule and its own text colour, and is
> distinct from the alert callouts above.
>
> — Someone wise

Nesting:

> Level one.
>
> > Level two, quoted inside the first.
> >
> > > Level three, as deep as this document goes.

## Links

Links carry their URL through OSC 8 where the terminal supports it, so the
address never takes up room on screen. In iTerm2 they are clickable.

- [termd on GitHub](https://github.com/PatchMon/termd)
- [Go documentation](https://pkg.go.dev)
- [Glamour](https://github.com/charmbracelet/glamour) — the prose renderer
- [Chroma](https://github.com/alecthomas/chroma) — the syntax highlighter

A bare URL: https://patchmon.net

## Images

### Local, inline

A second local image, square this time, to check that a different aspect ratio
is measured correctly:

![Concentric squares tile](./assets/tile.png)

### Remote

Remote images are never fetched while rendering, so this always falls back to
a callout — `o` still opens it in your browser:

![Go gopher](https://go.dev/doc/gopher/frontpage.png)

### Missing file

A path that does not resolve also falls back, rather than failing the render:

![Missing artwork](./assets/does-not-exist.png)

### Inside a sentence

An image that is part of a sentence ![inline icon](./assets/tile.png) stays
with the prose instead of becoming its own block.

A row of badges on one line is left to the prose renderer too, rather than
being collapsed into a single callout:

![CI](https://img.shields.io/badge/CI-passing-brightgreen) ![License](https://img.shields.io/badge/license-MIT-blue)

## Emphasis and Escapes

This paragraph mixes **bold**, *italic*, ***bold italic***, ~~strikethrough~~,
`inline code`, and :rocket: emoji in a single run of prose to check that the
styles compose rather than terminating one another.

Escaped punctuation stays literal: \*not italic\*, \`not code\`, \# not a
heading, and a backslash before a pipe \| in prose.

## Horizontal Rules

Above the rule.

---

Between two rules.

***

Below the rule.

## Definition Lists

Kitty protocol
: Transmits the image once, then occupies ordinary text cells. The only
  protocol that clips and scrolls like text.

iTerm2 protocol
: Draws a bitmap at the cursor. Cannot be clipped, so `termd` hides it while
  the block is partly scrolled.

Sixel
: Same anchoring constraint as iTerm2, with a smaller colour range.

## Search

Press `/` to search, `Enter` to confirm, then `n` and `N` to walk the matches.
The word haystack appears here, and haystack appears again in this sentence,
and a third haystack sits at the end of this paragraph so there is something to
cycle through. A fourth haystack lives in the table below.

| Term | Occurrences |
| --- | --- |
| haystack | 4 so far |
| needle | 0 |

## Long Prose

Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor
incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis
nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat.
Duis aute irure dolor in reprehenderit in voluptate velit esse cillum dolore eu
fugiat nulla pariatur. Excepteur sint occaecat cupidatat non proident, sunt in
culpa qui officia deserunt mollit anim id est laborum.

Sed ut perspiciatis unde omnis iste natus error sit voluptatem accusantium
doloremque laudantium, totam rem aperiam, eaque ipsa quae ab illo inventore
veritatis et quasi architecto beatae vitae dicta sunt explicabo. Nemo enim
ipsam voluptatem quia voluptas sit aspernatur aut odit aut fugit. This should
word-wrap to the document pane, and rewrap when you resize the window.

## Reload

Edit this file and save it while `termd` has it open. The document reloads in
place and keeps your scroll position — try changing this sentence.

## The End

If the outline is on the left, the banner rendered at the top, and you can
reach this section with `G`, everything is working. Press `q` to quit.
