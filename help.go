package main

import "strings"

// keyGroups is every list-view key binding, shown in the "?" help popup.
var keyGroups = []struct {
	name string
	keys [][2]string
}{
	{"move", [][2]string{
		{"j/k ↑/↓", "up/down"},
		{"g/G", "top/bottom"},
		{"ctrl+d/u", "half page"},
		{"ctrl+f/b", "full page"},
		{"h/l ←/→", "prev/next tab"},
		{"1-7", "jump to tab"},
		{"/", "search"},
	}},
	{"entries", [][2]string{
		{"+ / -", "episode +1 / −1"},
		{"p", "play (ani-cli)"},
		{"space", "set status"},
		{"a", "add"},
		{"enter, e", "edit"},
		{"d", "delete"},
		{"u", "undo"},
	}},
	{"view", [][2]string{
		{"s", "sort"},
		{"v", "history columns"},
		{"r", "hide waiting airing"},
		{"i", "toggle details"},
		{"t", "stats"},
		{"q", "quit"},
	}},
}

// helpLines lays out keyGroups in two columns if width allows.
func helpLines(width int) []line {
	group := func(i int) []line {
		g := keyGroups[i]
		ls := []line{{{labelStyle, g.name}}}
		for _, k := range g.keys {
			ls = append(ls, line{{keyStyle, "  " + padRight(k[0], 10)}, {valueStyle, k[1]}})
		}
		return ls
	}
	left := append(append(group(0), nil), group(2)...)
	right := group(1)
	colW := 0
	for _, l := range left {
		colW = max(colW, l.width())
	}
	if width < 2*colW+4 {
		return append(append(left, nil), right...)
	}
	out := make([]line, max(len(left), len(right)))
	for i := range out {
		var l line
		if i < len(left) {
			l = append(l, left[i]...)
		}
		if i < len(right) {
			l = append(append(l, seg{valueStyle, strings.Repeat(" ", colW+4-l.width())}), right[i]...)
		}
		out[i] = l
	}
	return out
}

func padRight(s string, n int) string {
	for len([]rune(s)) < n {
		s += " "
	}
	return s
}
