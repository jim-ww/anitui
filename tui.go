package main

import (
	"strings"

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
	modeFilterStatus
	modeInfo
	modeSort
	modeStats
	modePlayPrompt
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
	filterStatus filterStatusModel
	info         Anime
	sort         sortModel
	play         playPromptModel

	confirmTitle string
	status       string
	err          error

	externalTerminal bool
	quit             bool

	width, height int
}

// newModel builds the root model, seeded with the given initial status
// filter index (see statusFilterIndex), sort index (see sortOptionIndex),
// dates-column toggle, hide-recently-aired toggle, custom column list
// (see parseEmitFields), and external-terminal toggle — the same state
// "f"/"s"/"v"/"r" change at runtime (emitFields and externalTerminal aside,
// which have no runtime toggle), settable up front via flags.
func newModel(s *Store, filterIndex, sortIndex int, dates, hideRecentAiring bool, emitFields []emitField, externalTerminal bool) *Model {
	m := &Model{store: s, mode: modeList, externalTerminal: externalTerminal}
	m.list = listModel{
		filterIndex:      filterIndex,
		sortIndex:        sortIndex,
		dates:            dates,
		hideRecentAiring: hideRecentAiring,
		emitFields:       emitFields,
		pageSize:         20,
	}
	m.list.reload(s)
	return m
}

// run takes over the terminal and processes events until the user quits.
func (m *Model) run() error {
	scr, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()
	m.scr = scr
	m.width, m.height = scr.Size()
	m.list.resize(m.width, m.height)
	for !m.quit {
		m.draw()
		m.handle(<-scr.EventQ())
	}
	return nil
}

func (m *Model) handle(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventResize:
		m.width, m.height = ev.Size()
		m.list.resize(m.width, m.height)
		if m.scr != nil {
			m.scr.Sync()
		}
	case *playFinishedEvent:
		m.handlePlayFinished(ev.title, ev.ep, ev.err)
	case *tcell.EventKey:
		m.handleKey(keyName(ev))
	}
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
	case modeFilterStatus:
		m.updateFilterStatus(k)
	case modeSort:
		m.updateSort(k)
	case modePlayPrompt:
		m.updatePlayPrompt(k)
	case modeInfo, modeStats, modeHelp:
		// Read-only popups: any key closes them.
		m.mode = modeList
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
			m.status = "deleted " + m.confirmTitle
			m.refreshList()
		}
		m.mode = modeList
	}, modeList)
}

func (m *Model) draw() {
	m.scr.Clear()
	var y int
	switch m.mode {
	case modeForm, modeConfirmQuit, modeConfirmDiscard:
		y = m.drawLines(0, 0, m.form.lines())
	case modeInfo:
		y = m.drawLines(0, 0, infoLines(m.info))
	default:
		y = m.drawList()
	}

	prompt := ""
	switch m.mode {
	case modeConfirmDelete:
		prompt = "Delete \"" + m.confirmTitle + "\"? [y/n]"
	case modeConfirmQuit:
		prompt = "Discard unsaved changes and quit? [y/n]"
	case modeConfirmDiscard:
		prompt = "Discard unsaved changes? [y/n]"
	}
	if prompt != "" {
		y = m.drawLines(0, y, []line{{{warnStyle, prompt}}})
	}
	if m.status != "" {
		y = m.drawLines(0, y, []line{{{dimStyle, m.status}}})
	}
	if m.err != nil {
		m.drawLines(0, y, []line{{{warnStyle, m.err.Error()}}})
	}

	switch m.mode {
	case modeSelectStatus:
		m.popup(m.selectStatus.lines())
	case modeFilterStatus:
		m.popup(m.filterStatus.lines())
	case modeSort:
		m.popup(m.sort.lines())
	case modeStats:
		m.popup(statsLines(m.store.Entries(nil)))
	case modePlayPrompt:
		m.popup(m.play.lines())
	case modeHelp:
		m.popup(helpLines())
	}
	m.scr.Show()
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

// drawLines draws lines starting at (x, y), clipped to the screen, and
// returns the row after the last one.
func (m *Model) drawLines(x, y int, lines []line) int {
	return m.drawLinesIn(x, y, m.width, lines)
}

func (m *Model) drawLinesIn(x, y, maxX int, lines []line) int {
	for _, l := range lines {
		cx := x
		for _, s := range l {
			cx = m.put(cx, y, maxX, s.st, s.text)
		}
		y++
	}
	return y
}

// popup draws lines in a bordered box centered on the screen, over whatever
// is already drawn there, clamped to the screen size.
func (m *Model) popup(lines []line) {
	w := 0
	for _, l := range lines {
		w = max(w, l.width())
	}
	w = max(1, min(w, m.width-4))
	lines = lines[:max(0, min(len(lines), m.height-2))]
	bw, bh := w+4, len(lines)+2
	x, y := max(0, (m.width-bw)/2), max(0, (m.height-bh)/2)

	m.scr.FillArea(x, y, bw, bh, ' ', tcell.StyleDefault)
	bar := strings.Repeat("─", bw-2)
	m.put(x, y, x+bw, popupBorderStyle, "╭"+bar+"╮")
	m.put(x, y+bh-1, x+bw, popupBorderStyle, "╰"+bar+"╯")
	for i := 1; i < bh-1; i++ {
		m.put(x, y+i, x+1, popupBorderStyle, "│")
		m.put(x+bw-1, y+i, x+bw, popupBorderStyle, "│")
	}
	m.drawLinesIn(x+2, y+1, x+2+w, lines)
}
