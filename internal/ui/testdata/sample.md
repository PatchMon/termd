# termd Test Document

This is a test document for **termd** — the terminal markdown reader.

It exercises headings, code blocks, lists, tables, links, images, and more.

## Code Examples

Inline code: `fmt.Println("hello")` and some surrounding text.

Fenced Go block:

```go
package main

import "fmt"

func main() {
    // This heading inside a fence should NOT split sections:
    // # Not A Heading
    fmt.Println("Hello from termd!")
}
```

Shell example:

```bash
curl -fsSL https://raw.githubusercontent.com/PatchMon/termd/main/install.sh | sh
termd README.md
```

## Lists

### Unordered

- First item with **bold** text
- Second item with *italic* text
- Nested list:
  - Sub-item A
  - Sub-item B
    - Deep nested

### Ordered

1. Step one — install Go
2. Step two — clone the repo
3. Step three — run `./localbuild.sh`

### Task List

- [x] Parse markdown
- [x] Render with Glamour
- [x] Sidebar outline navigation
- [ ] Kitty inline image protocol
- [ ] Stdin pipe support

## Tables

| Feature         | Status | Notes                      |
|-----------------|--------|----------------------------|
| Heading outline | Done   | ATX headings split into nav |
| Fenced code     | Done   | Syntax highlighting via Chroma |
| Images          | Partial| Callout with path and alt  |
| Tables          | Done   | GFM table extension        |
| Emoji           | Done   | :rocket: :tada:            |

## Blockquotes

> This is a blockquote. It should be rendered with a left border
> and distinct styling from the body text.
>
> — Someone wise

Nested quote:

> Level 1
>
> > Level 2 nested blockquote
> >
> > > Level 3 — deep nesting

## Links

- [termd on GitHub](https://github.com/PatchMon/termd)
- [Go Documentation](https://pkg.go.dev)
- [Glamour](https://github.com/charmbracelet/glamour) — the rendering engine

## Images

Here is an image reference:

![Screenshot of termd](./screenshots/demo.png)

And a remote image:

![Go Gopher](https://go.dev/doc/gopher/frontpage.png)

## Horizontal Rules

Above the rule.

---

Below the rule.

***

Another separator above.

## Emphasis & Formatting

This paragraph has **bold**, *italic*, ***bold italic***, ~~strikethrough~~,
and `inline code` all mixed together in a single paragraph to test rendering.

## Long Paragraph

Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do eiusmod tempor
incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis
nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat.
Duis aute irure dolor in reprehenderit in voluptate velit esse cillum dolore eu
fugiat nulla pariatur. Excepteur sint occaecat cupidatat non proident, sunt in
culpa qui officia deserunt mollit anim id est laborum. This text should wrap
nicely within the viewport width that Glamour word-wraps to.

## Definition Lists

Term 1
: Definition of the first term.

Term 2
: Definition of the second term with `code` inside.

## Final Section

That's the end of the test document. If you can see this rendered in the right
pane with the outline on the left, everything is working.

Press **q** to quit.
