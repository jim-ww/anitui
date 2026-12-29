package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"
)

// formModel is a simple field-by-field editor for a single Anime entry.
// Text fields are backed by an input; Status is edited by cycling with
// left/right instead, since it has a fixed set of values.
type formModel struct {
	entry     Anime
	origEntry Anime
	origTitle string
	isNew     bool

	fields []Field
	cursor int
	inputs map[Field]*input

	err error
}

func newForm(entry Anime, isNew bool) formModel {
	f := formModel{
		entry:     entry,
		origEntry: entry,
		origTitle: entry.Title,
		isNew:     isNew,
		fields:    FieldList(),
		inputs:    make(map[Field]*input),
	}
	for _, field := range f.fields {
		if field == FieldStatus || field == FieldReleasing {
			continue
		}
		in := newInput(fieldValue(entry, field))
		f.inputs[field] = &in
	}
	return f
}

func fieldValue(a Anime, field Field) string {
	switch field {
	case FieldTitle:
		return a.Title
	case FieldProgress:
		return formatProgress(a.Progress)
	case FieldWatchSessions:
		return formatSessions(a.WatchSessions)
	case FieldRating:
		if a.Rating == nil {
			return ""
		}
		return strconv.FormatFloat(float64(*a.Rating), 'f', -1, 32)
	case FieldNotes:
		return a.NotesText()
	default:
		return ""
	}
}

func (m *Model) updateForm(k string) {
	m.err = nil
	f := &m.form
	field := f.fields[f.cursor]

	switch k {
	case "esc":
		if f.dirty() {
			m.mode = modeConfirmDiscard
		} else {
			m.mode = modeList
		}
	case "ctrl+s":
		m.saveForm()
	case "enter":
		if f.cursor == len(f.fields)-1 {
			m.saveForm()
		} else {
			f.cursor++
		}
	case "up", "shift+tab":
		f.cursor = (f.cursor - 1 + len(f.fields)) % len(f.fields)
	case "down", "tab":
		f.cursor = (f.cursor + 1) % len(f.fields)
	case "ctrl+t":
		in := f.inputs[FieldWatchSessions]
		in.set(appendToday(in.value(), f.entry.Status == StatusCompleted))
	default:
		f.err = nil
		switch field {
		case FieldStatus:
			switch k {
			case "left", "h":
				f.entry.Status = f.entry.Status.Prev()
			case "right", "l", "space":
				f.entry.Status = f.entry.Status.Next()
			}
		case FieldReleasing:
			if k == "left" || k == "right" || k == "space" || k == "h" || k == "l" {
				f.entry.Notes = withActivelyReleasing(f.entry.Notes, !f.entry.ActivelyReleasing())
			}
		default:
			f.inputs[field].handle(k)
		}
	}
}

func (m *Model) saveForm() {
	f := &m.form
	entry, err := f.build()
	if err == nil {
		if f.isNew {
			_, err = m.store.Add(entry)
		} else {
			_, err = m.store.Update(f.origTitle, entry)
		}
	}
	if err != nil {
		f.err = err
		var fe fieldError
		if errors.As(err, &fe) {
			f.cursor = slices.Index(f.fields, fe.field)
		}
		return
	}
	m.mode = modeList
	m.status = "saved " + entry.Title
	m.refreshListOn(entry.Title)
}

// fieldLabels and fieldHints are the form's on-screen label and help text
// for each field.
var (
	fieldLabels = map[Field]string{
		FieldTitle:         "Title",
		FieldProgress:      "Episode",
		FieldStatus:        "Status",
		FieldReleasing:     "Airing",
		FieldWatchSessions: "Watched on",
		FieldRating:        "Rating",
		FieldNotes:         "Notes",
	}
	fieldHints = map[Field]string{
		FieldTitle:         "Also what ani-cli searches for when playing.",
		FieldProgress:      "Last episode you watched. Empty if you haven't started.",
		FieldStatus:        "←/→ or space to change.",
		FieldReleasing:     "Still airing new episodes? space to toggle. Airing shows can be hidden with r until the next episode is likely out.",
		FieldWatchSessions: "Dates (YYYY-MM-DD) separated by ; — a | starts a rewatch. ctrl+t adds today.",
		FieldRating:        "Any number, e.g. 8.5. Empty if unrated.",
		FieldNotes:         "Free text. Searchable with /.",
	}
)

// appendToday adds today's date to a watch_sessions field value. If completed
// is true the entry has just finished a watch-through, so today starts a new
// session (a rewatch); otherwise it's added to the current, still-in-progress
// session. It's a no-op if today is already the most recent date recorded,
// so mashing ctrl+t doesn't pile up duplicate dates.
func appendToday(value string, completed bool) string {
	today := time.Now().Format(DateDisplayFormat)
	if value == "" {
		return today
	}
	if lastSessionDate(value) == today {
		return value
	}
	if completed {
		return value + sessionSep + today
	}
	return value + dateSep + today
}

// lastSessionDate returns the most recently recorded date in a
// watch_sessions field value, i.e. the last date of the last session.
func lastSessionDate(value string) string {
	sessions := strings.Split(value, sessionSep)
	dates := strings.Split(sessions[len(sessions)-1], dateSep)
	return dates[len(dates)-1]
}

// dirty reports whether any field has been changed from what the form was
// opened with, so esc or ctrl+c can warn before discarding it.
func (f formModel) dirty() bool {
	for _, field := range f.fields {
		switch field {
		case FieldStatus:
			if f.entry.Status != f.origEntry.Status {
				return true
			}
		case FieldReleasing:
			if f.entry.ActivelyReleasing() != f.origEntry.ActivelyReleasing() {
				return true
			}
		default:
			if strings.TrimSpace(f.inputs[field].value()) != strings.TrimSpace(fieldValue(f.origEntry, field)) {
				return true
			}
		}
	}
	return false
}

// build parses all field inputs into a Anime, validating as it goes.
// fieldError is a validation error for one form field.
type fieldError struct {
	field Field
	err   error
}

func (e fieldError) Error() string { return e.err.Error() }

func (f formModel) build() (Anime, error) {
	a := f.entry

	title := strings.TrimSpace(f.inputs[FieldTitle].value())
	if title == "" {
		return Anime{}, fieldError{FieldTitle, errors.New("title can't be empty")}
	}
	a.Title = title

	progressStr := strings.TrimSpace(f.inputs[FieldProgress].value())
	if progressStr == "" {
		a.Progress = nil
	} else {
		progress, err := strconv.Atoi(progressStr)
		if err != nil || progress < 0 {
			return Anime{}, fieldError{FieldProgress, fmt.Errorf("episode must be a whole number ≥ 0, not %q", progressStr)}
		}
		a.Progress = &progress
	}

	var err error
	if a.WatchSessions, err = parseSessions(f.inputs[FieldWatchSessions].value()); err != nil {
		return Anime{}, fieldError{FieldWatchSessions, err}
	}

	ratingStr := strings.TrimSpace(f.inputs[FieldRating].value())
	if ratingStr == "" {
		a.Rating = nil
	} else {
		r, err := strconv.ParseFloat(ratingStr, 32)
		if err != nil || r < 0 || math.IsNaN(r) || math.IsInf(r, 0) {
			return Anime{}, fieldError{FieldRating, fmt.Errorf("rating must be a number ≥ 0, not %q", ratingStr)}
		}
		rating := float32(r)
		a.Rating = &rating
	}

	a.Notes = withActivelyReleasing(f.inputs[FieldNotes].value(), f.entry.ActivelyReleasing())

	return a, nil
}

func (m *Model) drawForm() {
	f := &m.form
	const labelW = 12
	w := min(80, m.width-2)
	inW := max(4, w-6-labelW)
	title := "Edit anime"
	if f.isNew {
		title = "Add anime"
	}

	hint := wrap(fieldHints[f.fields[f.cursor]], w-6)
	h := 2 + 1 + len(f.fields) + 1 + len(hint) + 1
	if f.err != nil {
		h += 2
	}
	x, y := max(0, (m.width-w)/2), max(0, (m.height-h)/2)
	m.box(x, y, w, h, title)

	cy := y + 2
	for i, field := range f.fields {
		focused := i == f.cursor
		label := labelStyle
		if focused {
			label = keyStyle.Bold(true)
			m.put(x+1, cy, x+3, keyStyle, "›")
		}
		vx := m.put(x+3, cy, x+w-1, label, fmt.Sprintf("%-*s", labelW, fieldLabels[field]))
		switch field {
		case FieldStatus:
			st := tcell.StyleDefault.Foreground(f.entry.Status.Color())
			v := line{{st, f.entry.Status.Symbol() + " " + f.entry.Status.String()}}
			if focused {
				v = append(append(line{{dimStyle, "‹ "}}, v...), seg{dimStyle, " ›"})
			}
			m.drawLine(vx+1, cy, x+w-2, v)
		case FieldReleasing:
			box, text := "[ ]", " no"
			if f.entry.ActivelyReleasing() {
				box, text = "[x]", " yes"
			}
			m.drawLine(vx+1, cy, x+w-2, line{{keyStyle, box}, {valueStyle, text}})
		default:
			bg := fieldBg
			if focused {
				bg = selectedBg
			}
			st := tcell.StyleDefault.Background(bg)
			m.scr.FillArea(vx, cy, inW, 1, ' ', st)
			m.drawLine(vx+1, cy, vx+inW-1, f.inputs[field].segs(st, focused, inW-2))
		}
		cy++
	}
	cy++
	cy = m.drawLines(x+3, cy, x+w-3, y+h-1, linesOf(dimStyle, hint))
	if f.err != nil {
		m.drawLines(x+3, cy+1, x+w-3, y+h-1, []line{{{warnStyle, f.err.Error()}}})
	}
}

func linesOf(st tcell.Style, texts []string) []line {
	ls := make([]line, len(texts))
	for i, t := range texts {
		ls[i] = line{{st, t}}
	}
	return ls
}
