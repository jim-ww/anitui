package main

import (
	"errors"
	"fmt"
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
			return
		}
		m.mode = modeList
		m.status = "saved " + entry.Title
		m.refreshListOn(entry.Title)
	case "up", "shift+tab":
		f.cursor = (f.cursor - 1 + len(f.fields)) % len(f.fields)
	case "down", "tab":
		f.cursor = (f.cursor + 1) % len(f.fields)
	case "ctrl+t":
		in := f.inputs[FieldWatchSessions]
		in.set(appendToday(in.value(), f.entry.Status == StatusCompleted))
	default:
		switch field {
		case FieldStatus:
			switch k {
			case "left":
				f.entry.Status = f.entry.Status.Prev()
			case "right":
				f.entry.Status = f.entry.Status.Next()
			}
		case FieldReleasing:
			if k == "left" || k == "right" {
				f.entry.Notes = withActivelyReleasing(f.entry.Notes, !f.entry.ActivelyReleasing())
			}
		default:
			f.inputs[field].handle(k)
		}
	}
}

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
func (f formModel) build() (Anime, error) {
	a := f.entry

	title := strings.TrimSpace(f.inputs[FieldTitle].value())
	if title == "" {
		return Anime{}, errors.New("title cannot be empty")
	}
	a.Title = title

	progressStr := strings.TrimSpace(f.inputs[FieldProgress].value())
	if progressStr == "" {
		a.Progress = nil
	} else {
		progress, err := strconv.Atoi(progressStr)
		if err != nil || progress < 0 {
			return Anime{}, fmt.Errorf("progress must be a whole number ≥ 0, not %q", progressStr)
		}
		a.Progress = &progress
	}

	var err error
	if a.WatchSessions, err = parseSessions(f.inputs[FieldWatchSessions].value()); err != nil {
		return Anime{}, fmt.Errorf("watch_sessions: %w", err)
	}

	ratingStr := strings.TrimSpace(f.inputs[FieldRating].value())
	if ratingStr == "" {
		a.Rating = nil
	} else {
		r, err := strconv.ParseFloat(ratingStr, 32)
		if err != nil || r < 0 {
			return Anime{}, fmt.Errorf("rating must be a number ≥ 0, not %q", ratingStr)
		}
		rating := float32(r)
		a.Rating = &rating
	}

	a.Notes = withActivelyReleasing(f.inputs[FieldNotes].value(), f.entry.ActivelyReleasing())

	return a, nil
}

func (f formModel) lines() []line {
	title := "Edit"
	if f.isNew {
		title = "Add"
	}
	ls := []line{{{titleStyle, title + " anime"}}, nil}
	for i, field := range f.fields {
		label := fieldLabelStyle
		if i == f.cursor {
			label = fieldSelectedStyle
		}
		l := line{{label, fmt.Sprintf("  %-16s", field.String()+":")}}
		switch field {
		case FieldStatus:
			l = append(l, seg{fieldValueStyle, f.entry.Status.String() + " (" + f.entry.Status.Symbol() + ")"})
		case FieldReleasing:
			value := "no"
			if f.entry.ActivelyReleasing() {
				value = "yes"
			}
			l = append(l, seg{fieldValueStyle, value})
		default:
			l = append(append(l, seg{tcell.StyleDefault, "> "}), f.inputs[field].segs(tcell.StyleDefault, i == f.cursor)...)
		}
		ls = append(ls, l)
	}
	ls = append(ls, nil)
	if f.err != nil {
		ls = append(ls, line{{warnStyle, f.err.Error()}})
	}
	return append(ls,
		line{{dimStyle, "date format: YYYY-MM-DD, e.g. " + time.Now().Format(DateDisplayFormat)}},
		line{{helpStyle, "↑/↓ move  ←/→ change status/releasing  ctrl+t add today  ctrl+s save  esc cancel"}},
		nil,
	)
}
