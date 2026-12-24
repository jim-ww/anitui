package main

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

// filterStatusModel is a popup for picking which status to filter the list
// by. Replaces blindly cycling through statuses one "f" press at a time,
// which gave no visibility into what the next press would land on.
type filterStatusModel struct {
	cursor int
}

func (m *Model) updateFilterStatus(k string) {
	if m.pick(k, &m.filterStatus.cursor, len(statusFilters)) {
		m.list.filterIndex = m.filterStatus.cursor
		m.refreshList()
	}
}

func (f filterStatusModel) lines() []line {
	ls := []line{{{titleStyle, "Filter by status"}}}
	for i, s := range statusFilters {
		text, c := "all", color.PaletteColor(7)
		if s != nil {
			text, c = s.Symbol()+" "+s.String(), s.Color()
		}
		ls = append(ls, line{{pickStyle(tcell.StyleDefault.Foreground(c), i == f.cursor), "  " + text}})
	}
	return append(ls, line{{helpStyle, "↑/↓ move  enter apply  esc cancel"}})
}
