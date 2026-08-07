package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/PatchMon/termd/internal/ui"
	"github.com/PatchMon/termd/internal/version"
)

func main() {
	debug.SetMemoryLimit(512 * 1024 * 1024)

	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "-v", "--version", "version":
			fmt.Print(version.Full())
			if latest, available, err := version.CheckForUpdate(); err == nil {
				if available {
					fmt.Printf("\n  Update available: %s -> %s\n", version.Version, latest)
					fmt.Printf("  Run: %s\n", version.UpdateCommand())
				} else if version.Version != "dev" {
					fmt.Println("\n  You're on the latest version.")
				}
			}
			return
		case "-h", "--help", "help":
			printUsage()
			return
		}
	}

	if len(args) != 1 {
		printUsage()
		os.Exit(2)
	}

	path := args[0]
	if err := ui.Run(path); err != nil {
		fmt.Fprintf(os.Stderr, "termd: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`termd — terminal markdown reader

Usage:
  termd <file.md>     Open markdown in a split-pane viewer
  termd -v            Version and update check
  termd -h            This help

Outline (left):
  j / ↑ k / ↓         Move between headings
  Enter               Jump to selected section and focus document
  g / G               First / last section

Document (right):
  Tab / Esc           Switch between outline and document pane
  PgUp / PgDn etc.    Scroll the document (viewport keys)
  Mouse wheel         Scroll when the pointer is over the document
  Shift + drag        Select text (bypasses app mouse capture)
  c                   Copy the visible code block to clipboard
  o                   Open the visible image in your default viewer

Search:
  /                   Open the search bar (header)
  Enter               Confirm search and jump to first match
  n / N               Next / previous match
  Esc                 Clear search and return to normal mode

Live Reload:
  termd watches the file for changes and automatically reloads when saved.
  Your scroll position is preserved across reloads.

Markdown support:
  Tables            Box-drawn, sized to content, GFM column alignment
  Code blocks       Framed and labelled, syntax highlighted via Chroma
  Alerts            > [!NOTE] [!TIP] [!IMPORTANT] [!WARNING] [!CAUTION]
  Front matter      Leading YAML is shown as a metadata header
  Task lists        - [x] / - [ ] render as ✓ / ○

Images:
  Local images render inline where the terminal supports a graphics protocol:
    kitty      kitty, Ghostty, WezTerm, Konsole — scrolls with the document
    iterm2     iTerm2
    sixel      foot and other sixel terminals
  Anywhere else — including Termius, Terminal.app and Alacritty — images fall
  back to a one-line callout. Press o to open the visible image in your system
  viewer; remote images are never fetched while rendering.

  Only the kitty protocol integrates with scrolling. iTerm2 and sixel draw a
  bitmap at the cursor, so termd hides those images until the whole picture
  fits on screen.

Environment:
  TERMD_THEME        dark | light                    (default: detected)
  TERMD_HYPERLINKS   1 | 0                           (default: detected)
  TERMD_IMAGES       kitty | iterm2 | sixel | off    (default: detected)
                     Set this over SSH, where the outer terminal's identity
                     does not reach the remote shell.

Install:
  Linux, macOS, FreeBSD
    curl -fsSL \
      https://raw.githubusercontent.com/PatchMon/termd/main/install.sh | sh

  Windows (PowerShell)
    irm https://raw.githubusercontent.com/PatchMon/termd/main/install.ps1 | iex

  Any platform with Go
    go install github.com/PatchMon/termd@latest

`)
}
