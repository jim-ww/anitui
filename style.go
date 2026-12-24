package main

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

func fg(c int) tcell.Style {
	return tcell.StyleDefault.Foreground(color.PaletteColor(c))
}

var (
	accent = color.PaletteColor(14)

	brandStyle  = tcell.StyleDefault.Foreground(color.PaletteColor(0)).Background(accent).Bold(true)
	titleStyle  = fg(14).Bold(true)
	dimStyle    = fg(8)
	warnStyle   = fg(1).Bold(true)
	okStyle     = fg(2)
	keyStyle    = fg(14)
	borderStyle = fg(8)

	backdropStyle = fg(238)

	labelStyle     = fg(8)
	valueStyle     = tcell.StyleDefault
	ratingStyle    = fg(3)
	fieldWarnStyle = fg(3)

	// selectedBg marks the cursor row and the focused form field.
	selectedBg = color.PaletteColor(236)
	fieldBg    = color.PaletteColor(235)
)
