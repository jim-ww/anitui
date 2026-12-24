package main

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

func fg(c int) tcell.Style {
	return tcell.StyleDefault.Foreground(color.PaletteColor(c))
}

var (
	titleStyle = fg(14).Bold(true)
	dimStyle   = fg(8)
	warnStyle  = fg(1).Bold(true)
	helpStyle  = fg(8)

	fieldLabelStyle    = fg(3)
	fieldSelectedStyle = fg(1).Bold(true)
	fieldValueStyle    = fg(2)

	tableHeaderStyle    = fg(14).Bold(true)
	tableHighlightStyle = fg(0).Background(color.PaletteColor(14))

	popupBorderStyle = fg(14)
)
