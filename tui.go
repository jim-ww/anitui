package main

import (
	tea "charm.land/bubbletea/v2"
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

// Model is the root Bubble Tea model wiring the list and form sub-views.
type Model struct {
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

	width, height int
}

// newModel builds the root model, seeded with the given initial status
// filter index (see statusFilterIndex), sort index (see sortOptionIndex),
// dates-column toggle, hide-recently-aired toggle, custom column list
// (see parseEmitFields), and external-terminal toggle — the same state
// "f"/"s"/"v"/"r" change at runtime (emitFields and externalTerminal aside,
// which have no runtime toggle), settable up front via flags.
func newModel(s *Store, filterIndex, sortIndex int, dates, hideRecentAiring bool, emitFields []emitField, externalTerminal bool) Model {
	m := Model{store: s, mode: modeList, externalTerminal: externalTerminal}
	m.list = newListModel(s)
	m.list.filterIndex = filterIndex
	m.list.sortIndex = sortIndex
	m.list.dates = dates
	m.list.hideRecentAiring = hideRecentAiring
	m.list.emitFields = emitFields
	m.list = m.list.reload(s)
	return m
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list = m.list.resize(msg.Width, msg.Height)
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			if m.mode == modeForm && m.form.dirty() {
				m.mode = modeConfirmQuit
				return m, nil
			}
			return m, tea.Quit
		}

	case playFinishedMsg:
		return m.handlePlayFinished(msg), nil
	}

	switch m.mode {
	case modeList:
		return m.updateList(msg)
	case modeForm:
		return m.updateForm(msg)
	case modeConfirmDelete:
		return m.updateConfirmDelete(msg)
	case modeConfirmQuit:
		return m.updateConfirmQuit(msg)
	case modeConfirmDiscard:
		return m.updateConfirmDiscard(msg)
	case modeSelectStatus:
		return m.updateSelectStatus(msg)
	case modeFilterStatus:
		return m.updateFilterStatus(msg)
	case modeInfo:
		return m.updateInfo(msg)
	case modeSort:
		return m.updateSort(msg)
	case modeStats:
		return m.updateStats(msg)
	case modePlayPrompt:
		return m.updatePlayPrompt(msg)
	case modeHelp:
		return m.updateHelp(msg)
	}
	return m, nil
}

func (m Model) View() tea.View {
	var content string
	switch m.mode {
	case modeForm:
		content = m.form.View()
	case modeConfirmDelete:
		content = m.list.View() + "\n" + warnStyle.Render("Delete \""+m.confirmTitle+"\"? [y/n]")
	case modeConfirmQuit:
		content = m.form.View() + "\n" + warnStyle.Render("Discard unsaved changes and quit? [y/n]")
	case modeConfirmDiscard:
		content = m.form.View() + "\n" + warnStyle.Render("Discard unsaved changes? [y/n]")
	case modeSelectStatus:
		content = overlay(m.list.View(), m.selectStatus.View(), m.width, m.height)
	case modeFilterStatus:
		content = overlay(m.list.View(), m.filterStatus.View(), m.width, m.height)
	case modeInfo:
		content = infoView(m.info)
	case modeSort:
		content = overlay(m.list.View(), m.sort.View(), m.width, m.height)
	case modeStats:
		content = overlay(m.list.View(), statsView(m.store.Entries(nil)), m.width, m.height)
	case modePlayPrompt:
		content = overlay(m.list.View(), m.play.View(), m.width, m.height)
	case modeHelp:
		content = overlay(m.list.View(), helpView(), m.width, m.height)
	default:
		content = m.list.View()
	}
	if m.status != "" {
		content += "\n" + dimStyle.Render(m.status)
	}
	if m.err != nil {
		content += "\n" + warnStyle.Render(m.err.Error())
	}
	// Alt screen keeps the app on its own screen buffer; without it the
	// view shares the terminal's normal scrollback and the top of the
	// table (the header row) can end up scrolled/cut off.
	v := tea.NewView(content)
	v.AltScreen = true
	return v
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
	m.list = m.list.reload(m.store).highlight(title)
}
