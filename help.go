package main

import "fmt"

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

func helpLines() []line {
	ls := []line{{{titleStyle, "Keys"}}}
	for _, k := range listKeys {
		ls = append(ls, line{{fieldLabelStyle, fmt.Sprintf("  %-10s", k[0])}, {fieldValueStyle, k[1]}})
	}
	return append(ls, line{{helpStyle, "any key to close"}})
}
