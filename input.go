package main

import (
	"unicode"

	"github.com/gdamore/tcell/v3"
)

// input is a single-line text editor.
type input struct {
	text []rune
	pos  int
}

func newInput(s string) input {
	r := []rune(s)
	return input{text: r, pos: len(r)}
}

func (in *input) value() string { return string(in.text) }

func (in *input) set(s string) { *in = newInput(s) }

// handle applies an editing key and reports whether it was one.
func (in *input) handle(k string) bool {
	switch k {
	case "left", "ctrl+b":
		in.pos = max(0, in.pos-1)
	case "right", "ctrl+f":
		in.pos = min(len(in.text), in.pos+1)
	case "home", "ctrl+a":
		in.pos = 0
	case "end", "ctrl+e":
		in.pos = len(in.text)
	case "backspace", "ctrl+h":
		if in.pos > 0 {
			in.text = append(in.text[:in.pos-1], in.text[in.pos:]...)
			in.pos--
		}
	case "delete", "ctrl+d":
		if in.pos < len(in.text) {
			in.text = append(in.text[:in.pos], in.text[in.pos+1:]...)
		}
	case "ctrl+w", "alt+backspace":
		start := in.pos
		for start > 0 && unicode.IsSpace(in.text[start-1]) {
			start--
		}
		for start > 0 && !unicode.IsSpace(in.text[start-1]) {
			start--
		}
		in.text = append(in.text[:start], in.text[in.pos:]...)
		in.pos = start
	case "ctrl+u":
		in.text = in.text[in.pos:]
		in.pos = 0
	case "ctrl+k":
		in.text = in.text[:in.pos]
	case "space":
		in.insert(' ')
	default:
		r := []rune(k)
		if len(r) != 1 {
			return false
		}
		in.insert(r[0])
	}
	return true
}

func (in *input) insert(r rune) {
	in.text = append(in.text[:in.pos], append([]rune{r}, in.text[in.pos:]...)...)
	in.pos++
}

// segs renders the input within width columns (0 for unlimited),
// scrolled to keep the cursor in view, with a block cursor if it's focused.
func (in input) segs(st tcell.Style, focused bool, width int) line {
	text, pos := in.text, in.pos
	if width > 0 {
		start := 0
		if focused && pos >= width {
			start = pos - width + 1
		}
		text = text[start:min(len(text), start+width)]
		pos -= start
	}
	if !focused {
		return line{{st, string(text)}}
	}
	cur, after := " ", ""
	if pos < len(text) {
		cur, after = string(text[pos]), string(text[pos+1:])
	}
	return line{{st, string(text[:pos])}, {st.Reverse(true), cur}, {st, after}}
}
