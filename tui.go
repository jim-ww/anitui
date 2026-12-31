package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"
)

type mode int

const (
	modeList mode = iota
	modeForm
	modeConfirmDelete
	modeConfirmQuit
	modeConfirmDiscard
	modeSelectStatus
	modeInfo
	modeSort
	modeStats
	modePlayPrompt
	modeWatchedPrompt
	modeHelp
)

// Model is the root of the TUI: app state plus the screen it draws to.
type Model struct {
	scr   tcell.Screen
	store *Store

	mode         mode
	list         listModel
	form         formModel
	selectStatus selectStatusModel
	sort         sortModel
	play         playPromptModel

	// finished holds watched prompts waiting for the user to be back in the
	// list; watchedPrompt is the open one.
	finished      []playPromptModel
	watchedPrompt playPromptModel

	confirmTitle string
	status       string
	err          error

	externalTerminal bool
	quit             bool

	width, height int
	// tabHits maps header tab screen columns to status filter indices, for
	// mouse clicks.
	tabHits []tabHit
	// mouseDown suppresses repeated click handling while a button is held.
	mouseDown bool
}

type tabHit struct{ x0, x1, index int }

// newModel builds the root model, seeded with the given initial status
// filter index (see statusFilterIndex), sort index (see sortOptionIndex),
// dates-column toggle, hide-recently-aired toggle, custom column list
// (see parseEmitFields), and external-terminal toggle.
func newModel(s *Store, filterIndex, sortIndex int, dates, hideRecentAiring bool, emitFields []emitField, externalTerminal bool) *Model {
	m := &Model{store: s, mode: modeList, externalTerminal: externalTerminal}
	m.list = listModel{
		filterIndex:      filterIndex,
		sortIndex:        sortIndex,
		dates:            dates,
		hideRecentAiring: hideRecentAiring,
		emitFields:       emitFields,
		height:           20,
	}
	m.list.reload(s)
	return m
}

// escapeTimeout is how long a lone ESC waits for the rest of a possible
// escape sequence before counting as the esc key, on terminals that don't
// report keys unambiguously. Local terminals send a sequence in one write.
const escapeTimeout = 20 * time.Millisecond

// refreshInterval is how often the data file is checked for changes made by
// other instances.
const refreshInterval = time.Second

// saveFailedEvent reports a failed background write of the data file.
type saveFailedEvent struct {
	tcell.EventTime
	err error
}

// run takes over the terminal and processes events until the user quits.
// Saves happen in the background so the UI never waits on the disk; the
// last one is flushed before returning.
func (m *Model) run() (err error) {
	scr, err := tcell.NewScreen(tcell.OptEscapeTimeout(escapeTimeout))
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()
	scr.EnableMouse()
	m.scr = scr

	q := scr.EventQ()
	m.store.WriteInBackground(func(err error) {
		ev := &saveFailedEvent{err: err}
		ev.SetEventNow()
		select {
		case q <- ev:
		default:
		}
	})
	defer func() {
		if cerr := m.store.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("save: %w", cerr)
		}
	}()

	m.width, m.height = scr.Size()
	refresh := time.NewTicker(refreshInterval)
	defer refresh.Stop()
	for !m.quit {
		m.draw()
		select {
		case ev := <-scr.EventQ():
			m.handle(ev)
		case <-refresh.C:
			m.refresh()
		}
	}
	return nil
}

// refresh shows changes other instances made to the data file. An open form
// is left alone, as it edits the entry as it was when opened.
func (m *Model) refresh() {
	switch m.mode {
	case modeForm, modeConfirmQuit, modeConfirmDiscard:
		return
	}
	changed, err := m.store.Refresh()
	if err != nil {
		m.err = fmt.Errorf("reload: %w", err)
	} else if changed {
		m.refreshList()
	}
}

func (m *Model) handle(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventResize:
		m.width, m.height = ev.Size()
		if m.scr != nil {
			m.scr.Sync()
		}
	case *saveFailedEvent:
		m.err = fmt.Errorf("save failed: %w", ev.err)
	case *playFinishedEvent:
		m.handlePlayFinished(ev.title, ev.ep, ev.err)
	case *tcell.EventKey:
		m.handleKey(keyName(ev))
	case *tcell.EventMouse:
		m.handleMouse(ev)
	}
	m.promptWatched()
}

func (m *Model) handleKey(k string) {
	if k == "ctrl+c" {
		if m.mode == modeForm && m.form.dirty() {
			m.mode = modeConfirmQuit
		} else {
			m.quit = true
		}
		return
	}
	switch m.mode {
	case modeList:
		m.updateList(k)
	case modeForm:
		m.updateForm(k)
	case modeConfirmDelete:
		m.updateConfirmDelete(k)
	case modeConfirmQuit:
		m.confirm(k, func() { m.quit = true }, modeForm)
	case modeConfirmDiscard:
		m.confirm(k, func() { m.mode = modeList }, modeForm)
	case modeSelectStatus:
		m.updateSelectStatus(k)
	case modeSort:
		m.updateSort(k)
	case modePlayPrompt:
		m.updatePlayPrompt(k)
	case modeWatchedPrompt:
		m.updateWatchedPrompt(k)
	case modeInfo, modeStats, modeHelp:
		// Read-only popups: any key closes them.
		m.mode = modeList
	}
}

func (m *Model) handleMouse(ev *tcell.EventMouse) {
	btn := ev.Buttons()
	x, y := ev.Position()
	pressed := btn&tcell.Button1 != 0
	click := pressed && !m.mouseDown
	m.mouseDown = pressed
	if m.mode != modeList {
		if click && m.mode != modeForm && m.mode != modeConfirmQuit && m.mode != modeConfirmDiscard {
			m.mode = modeList // clicking anywhere closes a popup
		}
		return
	}
	l := &m.list
	switch {
	case btn&tcell.WheelUp != 0:
		l.moveTo(l.cursor - 3)
	case btn&tcell.WheelDown != 0:
		l.moveTo(l.cursor + 3)
	case click && y == 0:
		for _, h := range m.tabHits {
			if x >= h.x0 && x < h.x1 {
				m.setFilter(h.index)
			}
		}
	case click && y >= listTop && y < listTop+l.height:
		if i := l.offset + y - listTop; i < len(l.visible) {
			l.cursor = i
		}
	}
}

// confirm handles a y/n prompt: y runs yes, n or esc returns to back.
func (m *Model) confirm(k string, yes func(), back mode) {
	switch k {
	case "y":
		yes()
	case "n", "esc":
		m.mode = back
	}
}

func (m *Model) updateConfirmDelete(k string) {
	m.confirm(k, func() {
		if err := m.store.Delete(m.confirmTitle); err != nil {
			m.err = err
		} else {
			m.status = "deleted " + m.confirmTitle + " · u to undo"
			m.refreshList()
		}
		m.mode = modeList
	}, modeList)
}

func (m *Model) draw() {
	m.scr.Clear()
	m.drawList()
	m.drawStatusBar()
	if m.mode != modeList && m.mode != modeConfirmDelete {
		m.dimScreen()
	}

	switch m.mode {
	case modeForm, modeConfirmQuit, modeConfirmDiscard:
		m.drawForm()
	case modeSelectStatus:
		m.popup("Set status", m.selectStatus.lines())
	case modeSort:
		m.popup("Sort by", m.sort.lines())
	case modeStats:
		m.popup("Stats", statsLines(m.store.Entries(nil)))
	case modePlayPrompt:
		m.popup("Play", m.play.lines("play", "cancel"))
	case modeWatchedPrompt:
		m.popup("Watched up to", m.watchedPrompt.lines("mark watched", "skip"))
	case modeHelp:
		m.popup("Keys", helpLines(m.width-8))
	case modeInfo:
		if a, ok := m.list.selected(); ok {
			m.popup("Details", append(detailLines(a, min(70, m.width-6)), nil, line{{dimStyle, "any key to close"}}))
		}
	}
	m.scr.Show()
}

// drawStatusBar draws the bottom line: a prompt, error or message on the
// left (falling back to key hints), and the cursor position on the right.
func (m *Model) drawStatusBar() {
	y := m.height - 1
	var left line
	switch {
	case m.mode == modeConfirmDelete:
		left = line{{warnStyle, "delete \"" + m.confirmTitle + "\"?"}, {keyStyle, " y"}, {dimStyle, "/"}, {keyStyle, "n"}}
	case m.mode == modeConfirmQuit:
		left = line{{warnStyle, "discard changes and quit?"}, {keyStyle, " y"}, {dimStyle, "/"}, {keyStyle, "n"}}
	case m.mode == modeConfirmDiscard:
		left = line{{warnStyle, "discard changes?"}, {keyStyle, " y"}, {dimStyle, "/"}, {keyStyle, "n"}}
	case m.err != nil:
		left = line{{warnStyle, m.err.Error()}}
	case m.status != "":
		left = line{{okStyle, m.status}}
	case m.mode == modeForm:
		left = hints("tab", "next field", "ctrl+s", "save", "esc", "cancel")
	case m.list.searching:
		left = hints("enter", "keep filter", "esc", "clear")
	case len(m.list.visible) == 0:
		left = hints("a", "add", "←/→", "tab", "?", "help", "q", "quit")
	case m.width < narrowWidth:
		left = hints("p", "play", "+", "watched ep", "/", "search", "?", "help")
	default:
		left = hints("enter", "edit", "p", "play", "+", "watched ep", "space", "status", "/", "search", "?", "help")
	}
	right := line{}
	if n := len(m.list.visible); n > 0 {
		right = line{{dimStyle, strconv.Itoa(m.list.cursor+1) + "/" + strconv.Itoa(n) + " "}}
	}
	m.drawLine(1, y, m.width-right.width()-1, left)
	m.drawLine(m.width-right.width(), y, m.width, right)
}

// hints renders key/description pairs for the status bar.
func hints(pairs ...string) line {
	var l line
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			l = append(l, seg{dimStyle, "  "})
		}
		l = append(l, seg{keyStyle, pairs[i]}, seg{dimStyle, " " + pairs[i+1]})
	}
	return l
}

// refreshList reloads the list from the store, keeping the cursor on the
// entry it was on, if that's still listed.
func (m *Model) refreshList() {
	selected, _ := m.list.selected()
	m.refreshListOn(selected.Title)
}

// refreshListOn reloads the list from the store and moves the cursor to
// title (e.g. a just-added or renamed entry), if it's listed. Otherwise the
// cursor keeps its row position.
func (m *Model) refreshListOn(title string) {
	m.list.reload(m.store)
	m.list.highlight(title)
}

// keyName turns a key event into a name like "j", "G", "space", "enter",
// "shift+tab" or "ctrl+d", regardless of which keyboard protocol the
// terminal reports it with.
func keyName(ev *tcell.EventKey) string {
	var name string
	switch k := ev.Key(); k {
	case tcell.KeyRune:
		name = ev.Str()
		if name == " " {
			name = "space"
		}
	case tcell.KeyEnter:
		name = "enter"
	case tcell.KeyEsc:
		name = "esc"
	case tcell.KeyTab:
		name = "tab"
	case tcell.KeyBacktab:
		return "shift+tab"
	case tcell.KeyBackspace:
		name = "backspace"
	case tcell.KeyDelete:
		name = "delete"
	case tcell.KeyUp:
		name = "up"
	case tcell.KeyDown:
		name = "down"
	case tcell.KeyLeft:
		name = "left"
	case tcell.KeyRight:
		name = "right"
	case tcell.KeyHome:
		name = "home"
	case tcell.KeyEnd:
		name = "end"
	case tcell.KeyPgUp:
		name = "pgup"
	case tcell.KeyPgDn:
		name = "pgdown"
	default:
		switch {
		case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ:
			return "ctrl+" + string(rune('a'+k-tcell.KeyCtrlA))
		case k > 0 && k < ' ':
			return "ctrl+" + string(rune('a'+k-1))
		}
		return ""
	}
	mod := ev.Modifiers()
	if mod&tcell.ModShift != 0 && ev.Key() != tcell.KeyRune {
		name = "shift+" + name
	}
	if mod&tcell.ModAlt != 0 {
		name = "alt+" + name
	}
	if mod&tcell.ModCtrl != 0 {
		name = "ctrl+" + strings.ToLower(name)
	}
	return name
}

// seg is a run of text in one style; a line is a row of them.
type seg struct {
	st   tcell.Style
	text string
}

type line []seg

func (l line) width() int {
	w := 0
	for _, s := range l {
		w += displaywidth.String(s.text)
	}
	return w
}

// put draws text at (x, y), clipped at maxX, and returns the x after it.
func (m *Model) put(x, y, maxX int, st tcell.Style, text string) int {
	for text != "" && x < maxX {
		var w int
		text, w = m.scr.Put(x, y, text, st)
		if w == 0 {
			break
		}
		x += w
	}
	return x
}

func (m *Model) drawLine(x, y, maxX int, l line) int {
	for _, s := range l {
		x = m.put(x, y, maxX, s.st, s.text)
	}
	return x
}

// drawLines draws lines from (x, y) within maxX/maxY and returns the row
// after the last one.
func (m *Model) drawLines(x, y, maxX, maxY int, lines []line) int {
	for _, l := range lines {
		if y >= maxY {
			break
		}
		m.drawLine(x, y, maxX, l)
		y++
	}
	return y
}

// dimScreen fades everything drawn so far, as a backdrop for a popup.
func (m *Model) dimScreen() {
	for y := range m.height - 1 {
		for x := 0; x < m.width; {
			str, _, w := m.scr.Get(x, y)
			if str != "" && str != " " {
				m.scr.Put(x, y, str, backdropStyle)
			}
			x += max(1, w)
		}
	}
}

// box draws an empty bordered box with title in its top border.
func (m *Model) box(x, y, w, h int, title string) {
	m.scr.FillArea(x, y, w, h, ' ', tcell.StyleDefault)
	bar := strings.Repeat("─", max(0, w-2))
	m.put(x, y, x+w, borderStyle, "╭"+bar+"╮")
	m.put(x, y+h-1, x+w, borderStyle, "╰"+bar+"╯")
	for i := 1; i < h-1; i++ {
		m.put(x, y+i, x+1, borderStyle, "│")
		m.put(x+w-1, y+i, x+w, borderStyle, "│")
	}
	if title != "" {
		m.put(x+2, y, x+w-2, titleStyle, " "+title+" ")
	}
}

// popup draws lines in a titled box centered on the screen, over whatever
// is already drawn there, clamped to the screen size.
func (m *Model) popup(title string, lines []line) {
	w := displaywidth.String(title) + 2
	for _, l := range lines {
		w = max(w, l.width())
	}
	w = max(1, min(w, m.width-6))
	pad := 1 // blank row above and below the content, if there's room
	if len(lines)+4 > m.height {
		pad = 0
	}
	h := min(len(lines), m.height-2-2*pad)
	bw, bh := w+6, h+2+2*pad
	x, y := max(0, (m.width-bw)/2), max(0, (m.height-bh)/2)
	m.box(x, y, bw, bh, title)
	m.drawLines(x+3, y+1+pad, x+3+w, y+1+pad+h, lines)
}

// wrap breaks text into lines at most width columns wide, at spaces where
// possible.
func wrap(text string, width int) []string {
	width = max(1, width)
	var out []string
	for _, para := range strings.Split(text, "\n") {
		cur := ""
		for _, word := range strings.Fields(para) {
			for displaywidth.String(word) > width {
				if cur != "" {
					out, cur = append(out, cur), ""
				}
				head := displaywidth.TruncateString(word, width, "")
				if head == "" {
					head = string([]rune(word)[:1])
				}
				out, word = append(out, head), word[len(head):]
			}
			switch {
			case cur == "":
				cur = word
			case displaywidth.String(cur)+1+displaywidth.String(word) <= width:
				cur += " " + word
			default:
				out, cur = append(out, cur), word
			}
		}
		out = append(out, cur)
	}
	return out
}
