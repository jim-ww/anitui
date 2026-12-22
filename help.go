package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// listKeys is every list-view key binding, shown in the "?" help popup.
var listKeys = [][2]string{
	{"j/k, ↑/↓", "move"},
	{"ctrl+u/d", "half page up/down"},
	{"ctrl+b/f", "page up/down"},
	{"g/G", "top/bottom"},
	{"a", "add entry"},
	{"enter, e", "edit entry"},
	{"d", "delete entry"},
	{"p", "play episode"},
	{"space", "set status"},
	{"f", "filter by status"},
	{"s", "sort"},
	{"v", "toggle watch-history columns"},
	{"r", "hide recently watched airing shows"},
	{"i", "details"},
	{"t", "stats"},
	{"u", "undo"},
	{"/", "search title and notes"},
	{"?", "this help"},
	{"q", "quit"},
}

func (m Model) updateHelp(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyPressMsg); ok {
		m.mode = modeList
	}
	return m, nil
}

func helpView() string {
	sb := new(strings.Builder)
	fmt.Fprintln(sb, titleStyle.Render("Keys"))
	for _, k := range listKeys {
		fmt.Fprintln(sb, fieldLabelStyle.Render(fmt.Sprintf("  %-10s", k[0]))+fieldValueStyle.Render(k[1]))
	}
	fmt.Fprint(sb, helpStyle.Render("any key to close"))
	return sb.String()
}
