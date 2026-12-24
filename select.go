package main

import (
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v3"
)

// pick handles up/down/enter/esc in a popup list of n options. It closes the
// popup on enter or esc, and reports whether the choice was confirmed.
func (m *Model) pick(k string, cursor *int, n int) bool {
	switch k {
	case "up", "k":
		*cursor = (*cursor - 1 + n) % n
	case "down", "j":
		*cursor = (*cursor + 1) % n
	case "enter":
		m.mode = modeList
		return true
	case "esc":
		m.mode = modeList
	}
	return false
}

// pickStyle highlights the option under the cursor.
func pickStyle(st tcell.Style, selected bool) tcell.Style {
	if selected {
		return st.Bold(true).Underline(true)
	}
	return st
}

// selectStatusModel is a small popup for picking a new Status for one entry.
// Unlike list navigation, the choice only takes effect on enter — moving the
// cursor with up/down must not touch the store.
type selectStatusModel struct {
	title   string
	options []Status
	cursor  int
}

func newSelectStatusModel(entry Anime) selectStatusModel {
	options := StatusList()
	cursor := max(0, slices.Index(options, entry.Status))
	return selectStatusModel{title: entry.Title, options: options, cursor: cursor}
}

func (m *Model) updateSelectStatus(k string) {
	s := &m.selectStatus
	if !m.pick(k, &s.cursor, len(s.options)) {
		return
	}
	entry, err := m.store.FindByTitle(s.title)
	if err != nil {
		m.err = fmt.Errorf("select status: %w", err)
		return
	}
	entry.Status = s.options[s.cursor]
	updated, err := m.store.Update(entry.Title, entry)
	if err != nil {
		m.err = fmt.Errorf("update status: %w", err)
		return
	}
	m.refreshList()
	m.status = updated.Title + " -> " + updated.Status.String()
}

func (s selectStatusModel) lines() []line {
	ls := []line{{{titleStyle, "Status: " + s.title}}}
	for i, st := range s.options {
		style := pickStyle(tcell.StyleDefault.Foreground(st.Color()), i == s.cursor)
		ls = append(ls, line{{style, "  " + st.Symbol() + " " + st.String()}})
	}
	return append(ls, line{{helpStyle, "↑/↓ move  enter select  esc cancel"}})
}
