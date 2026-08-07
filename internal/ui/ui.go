package ui

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/PatchMon/termd/internal/mdutil"
	"github.com/PatchMon/termd/internal/render"
	"github.com/PatchMon/termd/internal/theme"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/term"
)

const (
	sidebarMin  = 22
	sidebarMax  = 36
	sidebarFrac = 0.22
)

// Run loads path and starts the TUI.
func Run(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(abs) //nolint:gosec // G304: path is explicit CLI argument
	if err != nil {
		return err
	}

	pal := theme.Detect()
	m := &model{
		path:         abs,
		pal:          pal,
		rnd:          render.New(pal),
		sel:          0,
		sbarTop:      0,
		sidebarFocus: true,
	}
	m.searchInput = newSearchInput(pal)
	m.loadSource(string(data))

	m.vp = viewport.New(60, 20)
	m.vp.MouseWheelEnabled = true

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func newSearchInput(pal theme.Palette) textinput.Model {
	ti := textinput.New()
	ti.Prompt = " / "
	ti.Placeholder = "search..."
	ti.CharLimit = 128
	headerBg := lipgloss.Color(pal.HeaderBg)
	ti.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Accent)).Bold(true).Background(headerBg)
	ti.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Text)).Background(headerBg)
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Muted)).Background(headerBg)
	ti.Cursor.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Accent))
	return ti
}

type model struct {
	path string
	pal  theme.Palette
	rnd  *render.Renderer

	rawSource   string
	frontMatter *mdutil.FrontMatter
	sections    []mdutil.Section
	srcs        []string

	vp       viewport.Model
	doc      *render.Document
	contentW int

	sel          int
	sbarTop      int
	sidebarW     int
	sidebarFocus bool
	width        int
	height       int
	err          string

	// Search state.
	searchInput textinput.Model
	searching   bool
	searchQuery string
	matchLines  []int // viewport line indices with matches
	matchIdx    int   // current match cursor (-1 = none)
	matchCount  int

	// Code block copy state.
	copyFlash      string
	copyFlashUntil time.Time
}

// loadSource parses raw markdown into the front matter, sections and section
// sources the renderer needs.
func (m *model) loadSource(raw string) {
	m.rnd.SetBaseDir(filepath.Dir(m.path))

	fm, body := mdutil.SplitFrontMatter(raw)
	m.rawSource = raw
	m.frontMatter = fm
	m.sections = mdutil.SplitByHeadings(body)
	m.srcs = make([]string, len(m.sections))
	for i := range m.sections {
		m.srcs[i] = m.sections[i].Source
	}
}

// reloadFile re-reads the markdown file from disk and rebuilds the document,
// preserving the current scroll position and selection as closely as possible.
func (m *model) reloadFile() {
	data, err := os.ReadFile(m.path) //nolint:gosec // G304: path is explicit CLI argument
	if err != nil {
		m.err = "reload: " + err.Error()
		return
	}

	if string(data) == m.rawSource {
		return
	}

	prevOffset := m.vp.YOffset
	prevSel := m.sel

	m.loadSource(string(data))
	m.rebuildLayout()

	m.vp.SetYOffset(prevOffset)
	if prevSel < len(m.sections) {
		m.sel = prevSel
	} else {
		m.sel = max(0, len(m.sections)-1)
	}
	m.ensureSelVisible()
	m.syncSelectionFromScroll()
}

func (m *model) innerHeight() int {
	h := m.height - 2 // header + footer
	if h < 3 {
		h = 3
	}
	return h
}

func (m *model) rebuildLayout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}

	sw := int(float64(m.width) * sidebarFrac)
	sw = min(max(sw, sidebarMin), sidebarMax)
	if sw >= m.width-12 {
		sw = max(18, m.width/5)
	}
	m.sidebarW = sw

	// Layout: sidebar(sidebarW-1) + sideScroll(1) + sep(1) + viewport(vpW) + vpScroll(1)
	contentW := m.width - m.sidebarW - 2
	if contentW < 10 {
		m.sidebarW = max(8, m.width/4)
		contentW = max(10, m.width-m.sidebarW-2)
	}
	m.contentW = contentW

	m.vp.Width = contentW
	m.vp.Height = m.innerHeight()

	doc, err := m.rnd.Build(m.srcs, m.frontMatter, contentW)
	if err != nil {
		m.err = err.Error()
		m.doc = nil
		m.vp.SetContent("")
		return
	}
	m.err = ""
	m.doc = doc
	m.applyContent()
	m.jumpToSelection()
}

// applyContent sets the viewport content, applying search highlighting if active.
func (m *model) applyContent() {
	if m.doc == nil {
		return
	}
	if m.searchQuery == "" {
		m.vp.SetContent(m.doc.ANSI)
		m.matchLines = nil
		m.matchIdx = -1
		m.matchCount = 0
		return
	}
	m.highlightSearch()
}

// codeBlockInView returns the index of the code block nearest the centre of
// the viewport, or -1 when none is visible.
func (m *model) codeBlockInView() int {
	if m.doc == nil || len(m.doc.CodeBlocks) == 0 {
		return -1
	}
	center := m.vp.YOffset + m.vp.Height/2
	vpTop, vpBot := m.vp.YOffset, m.vp.YOffset+m.vp.Height

	best, bestDist := -1, 1<<31-1
	for i, cb := range m.doc.CodeBlocks {
		if cb.End < vpTop || cb.Start > vpBot {
			continue
		}
		dist := center - (cb.Start+cb.End)/2
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			bestDist, best = dist, i
		}
	}
	return best
}

// copyCodeBlock copies the code block currently in view to the system clipboard.
func (m *model) copyCodeBlock() tea.Cmd {
	flash := func(msg string, d time.Duration) tea.Cmd {
		m.copyFlash = msg
		m.copyFlashUntil = time.Now().Add(d)
		return tea.Tick(d, func(time.Time) tea.Msg { return copyFlashExpired{} })
	}

	idx := m.codeBlockInView()
	if idx < 0 {
		return flash(" No code block in view ", 2*time.Second)
	}
	cb := m.doc.CodeBlocks[idx]
	if err := clipboard.WriteAll(cb.Content); err != nil {
		return flash(" Copy failed: "+err.Error()+" ", 3*time.Second)
	}
	lang := cb.Lang
	if lang == "" {
		lang = "code"
	}
	lines := strings.Count(cb.Content, "\n") + 1
	return flash(fmt.Sprintf(" ✓ Copied %s (%d lines) ", lang, lines), 2*time.Second)
}

// imageInView returns the index of the image callout nearest the centre of the
// viewport, or -1 when none is visible.
func (m *model) imageInView() int {
	if m.doc == nil || len(m.doc.Images) == 0 {
		return -1
	}
	center := m.vp.YOffset + m.vp.Height/2
	vpTop, vpBot := m.vp.YOffset, m.vp.YOffset+m.vp.Height

	best, bestDist := -1, 1<<31-1
	for i, im := range m.doc.Images {
		if im.Line < vpTop || im.Line > vpBot {
			continue
		}
		dist := center - im.Line
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			bestDist, best = dist, i
		}
	}
	return best
}

// openImage hands the visible image to the desktop's default viewer.
//
// Terminals cannot display bitmaps as text, so rather than pretend otherwise
// the reader gets a one-keystroke route to something that can.
func (m *model) openImage() tea.Cmd {
	flash := func(msg string, d time.Duration) tea.Cmd {
		m.copyFlash = msg
		m.copyFlashUntil = time.Now().Add(d)
		return tea.Tick(d, func(time.Time) tea.Msg { return copyFlashExpired{} })
	}

	idx := m.imageInView()
	if idx < 0 {
		return flash(" No image in view ", 2*time.Second)
	}
	target := m.doc.Images[idx].Target

	if err := validateOpenTarget(target); err != nil {
		return flash(" Cannot open: "+err.Error()+" ", 3*time.Second)
	}

	// Targets come from a document the user did not necessarily write, so they
	// are validated above before reaching the OS handler. No shell is involved.
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target) //nolint:gosec // G204: target validated by validateOpenTarget
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target) //nolint:gosec // G204: as above
	default:
		cmd = exec.Command("xdg-open", target) //nolint:gosec // G204: as above
	}
	if err := cmd.Start(); err != nil {
		return flash(" Open failed: "+err.Error()+" ", 3*time.Second)
	}
	// Reap the child so it does not linger as a zombie.
	go func() { _ = cmd.Wait() }()

	return flash(" ↗ Opened "+filepath.Base(target)+" ", 2*time.Second)
}

// imageExts are the extensions openImage will hand to the system viewer.
var imageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".svg": true, ".avif": true, ".tif": true, ".tiff": true,
	".ico": true, ".heic": true,
}

// validateOpenTarget checks that a target is safe to hand to the desktop's
// URL handler.
//
// A markdown file is untrusted input: it may name any path or scheme it likes.
// Passing that straight to xdg-open or open would let a document trigger a
// handler for an arbitrary scheme, or launch an executable or .desktop file
// that merely happens to sit at the referenced path. Restricting this to
// http(s) URLs and existing regular files with image extensions keeps the
// feature useful without turning a document into a launcher.
func validateOpenTarget(target string) error {
	if target == "" {
		return errors.New("no target")
	}

	// A Windows path such as C:\pictures\x.png parses as a URL with the
	// single-character scheme "c". No real scheme is one character, so treating
	// only longer ones as URLs keeps drive letters out of this branch — without
	// it, every local image on Windows is rejected as an unsupported scheme.
	if u, err := url.Parse(target); err == nil && len(u.Scheme) > 1 {
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			return nil
		case "file":
			// Fall through to the filesystem checks below.
			target = fileURLPath(u)
		default:
			return fmt.Errorf("unsupported scheme %q", u.Scheme)
		}
	}

	if !imageExts[strings.ToLower(filepath.Ext(target))] {
		return errors.New("not an image file")
	}
	info, err := os.Stat(target)
	if err != nil {
		return errors.New("file not found")
	}
	if !info.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	return nil
}

// fileURLPath converts a file:// URL to a filesystem path.
//
// On Windows the parsed path keeps a leading slash before the drive letter —
// file:///C:/x.png yields /C:/x.png — which no filesystem call accepts.
func fileURLPath(u *url.URL) string {
	p := u.Path
	if runtime.GOOS == "windows" {
		p = filepath.FromSlash(strings.TrimPrefix(p, "/"))
	}
	return p
}

type copyFlashExpired struct{}

// fileChanged is sent when the watched file is modified on disk.
type fileChanged struct{}

// watchFile returns a tea.Cmd that watches path for writes and sends
// fileChanged messages. It debounces rapid saves (e.g. editor write-rename).
func watchFile(path string) tea.Cmd {
	return func() tea.Msg {
		w, err := fsnotify.NewWatcher()
		if err != nil {
			return nil
		}
		defer w.Close() //nolint:errcheck // best-effort cleanup

		// Watch the directory so we catch rename-and-replace writes.
		dir := filepath.Dir(path)
		if err := w.Add(dir); err != nil {
			return nil
		}

		base := filepath.Base(path)
		for {
			select {
			case ev, ok := <-w.Events:
				if !ok {
					return nil
				}
				if filepath.Base(ev.Name) != base {
					continue
				}
				if ev.Op&(fsnotify.Write|fsnotify.Create) == 0 {
					continue
				}
				// Debounce: wait for rapid successive writes (editor save) to settle.
				time.Sleep(150 * time.Millisecond)
				return fileChanged{}
			case _, ok := <-w.Errors:
				if !ok {
					return nil
				}
			}
		}
	}
}

// highlightSearch scans rendered lines for the query and highlights matches
// without discarding the surrounding styling.
func (m *model) highlightSearch() {
	if m.doc == nil || m.searchQuery == "" {
		return
	}
	q := strings.ToLower(m.searchQuery)
	lines := strings.Split(m.doc.ANSI, "\n")
	m.matchLines = nil

	for i, line := range lines {
		if strings.Contains(strings.ToLower(ansi.Strip(line)), q) {
			m.matchLines = append(m.matchLines, i)
		}
	}
	m.matchCount = len(m.matchLines)

	if m.matchIdx >= m.matchCount || (m.matchIdx < 0 && m.matchCount > 0) {
		m.matchIdx = 0
	}

	currentLine := -1
	if m.matchIdx >= 0 && m.matchIdx < len(m.matchLines) {
		currentLine = m.matchLines[m.matchIdx]
	}

	hiStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(m.pal.SearchBg)).
		Foreground(lipgloss.Color(m.pal.SearchFg)).
		Bold(true)
	curStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(m.pal.CurrentBg)).
		Foreground(lipgloss.Color(m.pal.SearchFg)).
		Bold(true)

	for _, i := range m.matchLines {
		style := hiStyle
		if i == currentLine {
			style = curStyle
		}
		lines[i] = highlightInLine(lines[i], q, style)
	}

	m.vp.SetContent(strings.Join(lines, "\n"))
}

// highlightInLine wraps every case-insensitive occurrence of queryLow in an
// ANSI-styled line, leaving the styling outside matches byte-identical.
//
// Rebuilding the line from stripped text would be far simpler but strips every
// colour from any line that happens to contain a match, so a search turns the
// document monochrome one line at a time.
func highlightInLine(line, queryLow string, style lipgloss.Style) string {
	if queryLow == "" {
		return line
	}
	plain := ansi.Strip(line)
	if !strings.Contains(strings.ToLower(plain), queryLow) {
		return line
	}

	var b strings.Builder
	// sgr accumulates the escape sequences in force, so styling can be
	// restored after a highlighted span interrupts it.
	var sgr strings.Builder

	plainPos := 0
	low := strings.ToLower(plain)
	i := 0

	for i < len(line) {
		if seq, n, isSGR, ok := ansiSequenceAt(line, i); ok {
			b.WriteString(seq)
			if isSGR {
				if isResetSGR(seq) {
					sgr.Reset()
				} else {
					sgr.WriteString(seq)
				}
			}
			i += n
			continue
		}

		// A match may start here; matches are located in the stripped text.
		if idx := strings.Index(low[plainPos:], queryLow); idx == 0 {
			matchLen := len(queryLow)
			b.WriteString(style.Render(plain[plainPos : plainPos+matchLen]))
			b.WriteString(sgr.String())

			// Skip the matched span in the original, tracking any styling it
			// contained so the restored state stays accurate.
			consumed := 0
			for i < len(line) && consumed < matchLen {
				if seq, n, isSGR, ok := ansiSequenceAt(line, i); ok {
					if isSGR {
						if isResetSGR(seq) {
							sgr.Reset()
						} else {
							sgr.WriteString(seq)
						}
					}
					i += n
					continue
				}
				sz := runeLen(line[i:])
				i += sz
				consumed += sz
			}
			plainPos += matchLen
			continue
		}

		sz := runeLen(line[i:])
		b.WriteString(line[i : i+sz])
		i += sz
		plainPos += sz
	}
	return b.String()
}

// runeLen returns the byte length of the rune at the start of s, treating
// invalid bytes as single-byte so the caller always advances.
func runeLen(s string) int {
	if s == "" {
		return 0
	}
	for i := 1; i <= len(s); i++ {
		if i == len(s) || s[i]&0xC0 != 0x80 { // next byte is not a continuation
			return i
		}
	}
	return 1
}

// ansiSequenceAt reports whether an escape sequence starts at s[i], returning
// it, its byte length, and whether it is an SGR (colour/attribute) sequence.
func ansiSequenceAt(s string, i int) (seq string, n int, isSGR, ok bool) {
	if i >= len(s) || s[i] != '\x1b' || i+1 >= len(s) {
		return "", 0, false, false
	}
	switch s[i+1] {
	case '[': // CSI
		for j := i + 2; j < len(s); j++ {
			c := s[j]
			if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
				return s[i : j+1], j + 1 - i, c == 'm', true
			}
		}
		return s[i:], len(s) - i, false, true
	case ']': // OSC, terminated by BEL or ST
		for j := i + 2; j < len(s); j++ {
			if s[j] == '\a' {
				return s[i : j+1], j + 1 - i, false, true
			}
			if s[j] == '\x1b' && j+1 < len(s) && s[j+1] == '\\' {
				return s[i : j+2], j + 2 - i, false, true
			}
		}
		return s[i:], len(s) - i, false, true
	default:
		return s[i : i+2], 2, false, true
	}
}

// isResetSGR reports whether seq clears all attributes.
func isResetSGR(seq string) bool {
	return seq == "\x1b[0m" || seq == "\x1b[m"
}

func (m *model) jumpToSelection() {
	if m.doc == nil || m.sel < 0 || m.sel >= len(m.doc.SectionOffsets) {
		return
	}
	m.vp.SetYOffset(m.doc.SectionOffsets[m.sel])
}

// syncSelectionFromScroll updates the sidebar highlight to match whichever
// section the viewport is currently scrolled to.
func (m *model) syncSelectionFromScroll() {
	if m.doc == nil || len(m.doc.SectionOffsets) == 0 {
		return
	}
	y := m.vp.YOffset
	best := 0
	for i, off := range m.doc.SectionOffsets {
		if off <= y {
			best = i
		} else {
			break
		}
	}
	if best != m.sel {
		m.sel = best
		m.ensureSelVisible()
	}
}

func (m *model) jumpToMatch() {
	if m.matchIdx < 0 || m.matchIdx >= len(m.matchLines) {
		return
	}
	line := m.matchLines[m.matchIdx]
	m.vp.SetYOffset(max(0, line-m.vp.Height/3))
	m.highlightSearch()
}

func (m *model) Init() tea.Cmd {
	getSize := func() tea.Msg {
		fd := int(os.Stdout.Fd()) //nolint:gosec // G115: fd is always small
		w, h, err := term.GetSize(fd)
		if err != nil || w <= 0 || h <= 0 {
			return tea.WindowSizeMsg{Width: 100, Height: 30}
		}
		return tea.WindowSizeMsg{Width: w, Height: h}
	}
	return tea.Batch(getSize, watchFile(m.path))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case fileChanged:
		m.reloadFile()
		return m, watchFile(m.path)

	case copyFlashExpired:
		m.copyFlash = ""
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.searchInput.Width = m.width - 10
		m.rebuildLayout()
		m.clampSidebarScroll()
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			return m.updateSearch(msg)
		}
		switch msg.String() {
		case "c":
			return m, m.copyCodeBlock()
		case "o":
			return m, m.openImage()
		}
		if m.handleKey(msg) {
			return m, tea.Quit
		}
		if !m.sidebarFocus {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			m.syncSelectionFromScroll()
			return m, cmd
		}
		return m, nil

	case tea.MouseMsg:
		if !m.searching {
			m.handleMouse(msg)
		}
		return m, nil
	}

	if m.searching {
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.searchQuery = m.searchInput.Value()
		m.searching = false
		m.searchInput.Blur()
		if m.searchQuery != "" {
			m.matchIdx = 0
			m.applyContent()
			m.jumpToMatch()
			m.sidebarFocus = false
		}
		return m, nil
	case "esc":
		m.searching = false
		m.searchInput.Blur()
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}

	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)

	// Live-update matches as you type.
	q := m.searchInput.Value()
	if q != m.searchQuery {
		m.searchQuery = q
		m.matchIdx = 0
		m.applyContent()
		if len(m.matchLines) > 0 {
			m.jumpToMatch()
		}
	}
	return m, cmd
}

func (m *model) handleKey(msg tea.KeyMsg) (quit bool) {
	switch msg.String() {
	case "ctrl+c":
		return true
	case "q":
		if m.searchQuery != "" {
			m.clearSearch()
			return false
		}
		return true
	case "/":
		m.searching = true
		m.searchInput.SetValue(m.searchQuery)
		m.searchInput.Focus()
		return false
	case "tab", "esc":
		if m.searchQuery != "" {
			m.clearSearch()
			return false
		}
		m.sidebarFocus = !m.sidebarFocus
		return false
	case "n":
		if m.searchQuery != "" && m.matchCount > 0 {
			m.matchIdx = (m.matchIdx + 1) % m.matchCount
			m.jumpToMatch()
			return false
		}
	case "N":
		if m.searchQuery != "" && m.matchCount > 0 {
			m.matchIdx = (m.matchIdx - 1 + m.matchCount) % m.matchCount
			m.jumpToMatch()
			return false
		}
	}

	if m.sidebarFocus {
		switch msg.String() {
		case "up", "k":
			if m.sel > 0 {
				m.sel--
				m.ensureSelVisible()
				m.jumpToSelection()
			}
		case "down", "j":
			if m.sel < len(m.sections)-1 {
				m.sel++
				m.ensureSelVisible()
				m.jumpToSelection()
			}
		case "enter", "l", "right":
			m.sidebarFocus = false
			m.jumpToSelection()
		case "g":
			m.sel = 0
			m.ensureSelVisible()
			m.jumpToSelection()
		case "G":
			m.sel = max(0, len(m.sections)-1)
			m.ensureSelVisible()
			m.jumpToSelection()
		}
	}
	return false
}

func (m *model) clearSearch() {
	m.searchQuery = ""
	m.matchLines = nil
	m.matchIdx = -1
	m.matchCount = 0
	m.searchInput.SetValue("")
	m.applyContent()
}

func (m *model) handleMouse(msg tea.MouseMsg) {
	my, mx := msg.Y, msg.X

	if my < 1 || my >= m.height-1 {
		return
	}

	if msg.Action == tea.MouseActionPress &&
		(msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown ||
			msg.Button == tea.MouseButtonWheelLeft || msg.Button == tea.MouseButtonWheelRight) {
		if mx >= m.sidebarW+1 {
			m.sidebarFocus = false
			m.vp, _ = m.vp.Update(msg)
			m.syncSelectionFromScroll()
		}
		return
	}

	if msg.Action != tea.MouseActionPress {
		return
	}
	if mx < m.sidebarW {
		m.sidebarFocus = true
		idx := m.sbarTop + (my - 1)
		if idx >= 0 && idx < len(m.sections) {
			m.sel = idx
			m.jumpToSelection()
		}
		return
	}
	m.sidebarFocus = false
}

func (m *model) ensureSelVisible() {
	avail := m.innerHeight()
	if avail < 1 {
		return
	}
	if m.sel < m.sbarTop {
		m.sbarTop = m.sel
	}
	if m.sel >= m.sbarTop+avail {
		m.sbarTop = m.sel - avail + 1
	}
	m.clampSidebarScroll()
}

func (m *model) clampSidebarScroll() {
	avail := m.innerHeight()
	if avail < 1 {
		return
	}
	maxTop := max(0, len(m.sections)-avail)
	m.sbarTop = min(max(m.sbarTop, 0), maxTop)
}

// View composes the full TUI frame:
//
//	[header — filename or search bar]
//	[sidebar | sep | viewport        ]
//	[footer — status line            ]
func (m *model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	innerH := m.innerHeight()

	header := m.renderHeader()
	sidebar := m.renderSidebar(innerH)
	sideScroll := m.renderScrollbar(innerH, len(m.sections), innerH, m.sbarTop, m.sidebarFocus)

	sepStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(m.pal.SidebarBg)).
		Foreground(lipgloss.Color(m.pal.Border))
	sepLines := make([]string, innerH)
	for i := range sepLines {
		sepLines[i] = sepStyle.Render("│")
	}
	sep := strings.Join(sepLines, "\n")

	vpLines := strings.Split(m.vp.View(), "\n")
	for len(vpLines) < innerH {
		vpLines = append(vpLines, "")
	}
	vpLines = vpLines[:innerH]
	m.clipAnchoredImages(vpLines)
	content := strings.Join(vpLines, "\n")

	vpTotalLines := 1
	if m.doc != nil {
		vpTotalLines = strings.Count(m.doc.ANSI, "\n") + 1
	}
	vpScroll := m.renderScrollbar(innerH, vpTotalLines, m.vp.Height, m.vp.YOffset, !m.sidebarFocus)

	middle := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, sideScroll, sep, content, vpScroll)
	return header + "\n" + middle + "\n" + m.statusLine()
}

// clipAnchoredImages blanks image payloads that are not wholly on screen.
//
// iTerm2 and sixel images are bitmaps drawn at the cursor, not text cells, so
// the terminal will happily paint one straight over the status bar or past the
// bottom of the pane when it is only half scrolled into view. Kitty's
// placeholder cells need none of this: they are ordinary characters that clip
// like any other text, which is why it is the preferred protocol.
//
// visible is modified in place and indexes from the top of the document pane.
func (m *model) clipAnchoredImages(visible []string) {
	if m.doc == nil {
		return
	}
	top := m.vp.YOffset
	bottom := top + len(visible)

	for _, im := range m.doc.Images {
		if !im.Anchored {
			continue
		}
		if im.Line >= top && im.Line+im.Rows <= bottom {
			continue // fully visible, safe to draw
		}
		// Blank every row of the block that falls inside the window.
		for row := im.Line; row < im.Line+im.Rows; row++ {
			if idx := row - top; idx >= 0 && idx < len(visible) {
				visible[idx] = ""
			}
		}
	}
}

// renderSidebar draws the outline. Heading depth is carried by weight and
// colour as well as indentation, so nesting is legible at a glance instead of
// every entry looking alike.
func (m *model) renderSidebar(innerH int) string {
	sideTextW := m.sidebarW - 1
	sidebarBg := lipgloss.Color(m.pal.SidebarBg)

	base := lipgloss.NewStyle().Width(sideTextW).Background(sidebarBg)

	lines := make([]string, 0, innerH)
	for i := m.sbarTop; i < len(m.sections) && len(lines) < innerH; i++ {
		sec := m.sections[i]
		selected := i == m.sel

		// Depth 0 and 1 sit flush; deeper levels step in two columns each.
		indent := 0
		if sec.Level > 1 {
			indent = min(3, sec.Level-1) * 2
		}

		st := base
		switch {
		case selected:
			st = st.Background(lipgloss.Color(m.pal.SelBg)).
				Foreground(lipgloss.Color(m.pal.Accent)).Bold(true)
		case sec.Level <= 1:
			st = st.Foreground(lipgloss.Color(m.pal.Heading)).Bold(true)
		case sec.Level == 2:
			st = st.Foreground(lipgloss.Color(m.pal.Text))
		default:
			st = st.Foreground(lipgloss.Color(m.pal.Muted))
		}

		marker := " "
		if selected {
			marker = "▌"
		}

		label := sec.Title
		avail := sideTextW - 2 - indent
		if avail < 4 {
			avail = 4
		}
		if r := []rune(label); len(r) > avail {
			label = string(r[:avail-1]) + "…"
		}

		lines = append(lines, st.Render(marker+" "+strings.Repeat(" ", indent)+label))
	}

	blank := base.Foreground(lipgloss.Color(m.pal.Muted))
	for len(lines) < innerH {
		lines = append(lines, blank.Render(""))
	}
	return strings.Join(lines, "\n")
}

func (m *model) renderHeader() string {
	headerBg := lipgloss.Color(m.pal.HeaderBg)
	hdrStyle := lipgloss.NewStyle().Width(m.width).Background(headerBg)

	if m.searching {
		matchInfo := ""
		if m.searchInput.Value() != "" {
			matchInfo = fmt.Sprintf("  %d matches", m.matchCount)
		}
		return hdrStyle.Render(m.searchInput.View() +
			lipgloss.NewStyle().Foreground(lipgloss.Color(m.pal.Muted)).
				Background(headerBg).Render(matchInfo))
	}

	left := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.pal.Accent)).
		Background(headerBg).
		Bold(true).
		Padding(0, 1).
		Render(filepath.Base(m.path))

	right := ""
	switch {
	case m.copyFlash != "" && time.Now().Before(m.copyFlashUntil):
		right = lipgloss.NewStyle().
			Foreground(lipgloss.Color(m.pal.HeaderBg)).
			Background(lipgloss.Color(m.pal.Success)).
			Bold(true).
			Render(m.copyFlash)
	case m.searchQuery != "":
		pos := "0/0"
		if m.matchCount > 0 {
			pos = fmt.Sprintf("%d/%d", m.matchIdx+1, m.matchCount)
		}
		right = lipgloss.NewStyle().
			Foreground(lipgloss.Color(m.pal.SearchBg)).
			Background(headerBg).
			Render(fmt.Sprintf(" %s  [%s]  ", m.searchQuery, pos))
	}

	gap := max(0, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	return hdrStyle.Render(left + strings.Repeat(" ", gap) + right)
}

func (m *model) statusLine() string {
	pane := "outline"
	if !m.sidebarFocus {
		pane = "document"
	}
	pct := 0
	if m.doc != nil {
		pct = int(m.vp.ScrollPercent() * 100)
	}
	left := fmt.Sprintf("  %s  ·  %d%%", pane, pct)

	// Naming the block that c would copy removes the guesswork about which
	// one is "in view".
	right := "/ search · tab pane · q quit  "
	if m.imageInView() >= 0 {
		right = "o open image · " + right
	}
	if idx := m.codeBlockInView(); idx >= 0 {
		lang := m.doc.CodeBlocks[idx].Lang
		if lang == "" {
			lang = "code"
		}
		right = "c copy " + lang + " · " + right
	}
	if m.searchQuery != "" {
		right = "n/N next/prev · esc clear · q quit  "
	}
	if m.err != "" {
		left = "  ERR: " + m.err
	}

	gap := max(0, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	return lipgloss.NewStyle().
		Width(m.width).
		Background(lipgloss.Color(m.pal.HeaderBg)).
		Foreground(lipgloss.Color(m.pal.Muted)).
		Render(left + strings.Repeat(" ", gap) + right)
}

// renderScrollbar builds a 1-character-wide scrollbar column.
// trackH is the rendered height; totalItems is the total scrollable count;
// visibleItems is how many fit on screen; offset is the first visible item.
// active highlights the thumb when the pane is focused.
func (m *model) renderScrollbar(trackH, totalItems, visibleItems, offset int, active bool) string {
	if trackH <= 0 {
		return ""
	}
	scrollBg := lipgloss.Color(m.pal.ScrollBg)
	trackStyle := lipgloss.NewStyle().Background(scrollBg).Foreground(lipgloss.Color(m.pal.ScrollThumb))
	thumbColor := m.pal.ScrollThumb
	if active {
		thumbColor = m.pal.ScrollThumbActive
	}
	thumbStyle := lipgloss.NewStyle().Background(scrollBg).Foreground(lipgloss.Color(thumbColor))

	// If everything fits, show a full-height thin track (no thumb).
	if totalItems <= visibleItems {
		lines := make([]string, trackH)
		for i := range lines {
			lines[i] = trackStyle.Render(" ")
		}
		return strings.Join(lines, "\n")
	}

	thumbSize := max(1, trackH*visibleItems/totalItems)
	if thumbSize >= trackH {
		thumbSize = trackH - 1
	}

	maxOffset := max(1, totalItems-visibleItems)
	thumbPos := offset * (trackH - thumbSize) / maxOffset
	thumbPos = min(max(thumbPos, 0), trackH-thumbSize)

	lines := make([]string, trackH)
	for i := range lines {
		if i >= thumbPos && i < thumbPos+thumbSize {
			lines[i] = thumbStyle.Render("┃")
		} else {
			lines[i] = trackStyle.Render(" ")
		}
	}
	return strings.Join(lines, "\n")
}
