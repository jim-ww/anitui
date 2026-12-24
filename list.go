package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"
)

// narrowWidthThreshold is the terminal width below which the status column
// falls back to a single symbol — spelling out "plan to watch" just doesn't
// fit a narrow terminal, and the symbols are only meant to be a space-saving
// stand-in, not the primary way statuses are shown.
const narrowWidthThreshold = 90

// emitField identifies one displayable column, as named on the -emit flag.
type emitField string

const (
	emitStatus   emitField = "status"
	emitTitle    emitField = "title"
	emitProgress emitField = "progress"
	emitRating   emitField = "rating"
	emitLast     emitField = "last"
	emitStarted  emitField = "started"
	emitRewatch  emitField = "rewatch"
	emitNotes    emitField = "notes"
)

// emitFieldList is every valid -emit field, in the order they're listed in
// error/help messages.
func emitFieldList() []emitField {
	return []emitField{emitStatus, emitTitle, emitProgress, emitRating, emitLast, emitStarted, emitRewatch, emitNotes}
}

func validEmitField(f emitField) bool {
	return slices.Contains(emitFieldList(), f)
}

// column is one table column; width 0 means it takes up the remaining space.
type column struct {
	field emitField
	title string
	width int
}

// columnsFor builds the table's columns for the current display state. With
// emit set (via -emit), it takes over entirely: exactly those columns are
// shown, in that order, and dates no longer applies. Otherwise dates picks
// between the default progress/rating columns and the "v"-toggled
// watch-history columns. wide picks a spelled-out or symbol status column.
func columnsFor(wide, dates bool, emit []emitField) []column {
	if emit == nil {
		emit = []emitField{emitStatus, emitTitle, emitProgress, emitRating}
		if dates {
			emit = []emitField{emitStatus, emitTitle, emitLast, emitStarted, emitRewatch}
		}
	}
	cols := make([]column, len(emit))
	for i, f := range emit {
		cols[i] = columnFor(f, wide)
	}
	return cols
}

func columnFor(f emitField, wide bool) column {
	switch f {
	case emitStatus:
		if wide {
			return column{f, "Status", 14}
		}
		return column{f, "St", 4}
	case emitTitle:
		return column{f, "Title", 0}
	case emitProgress:
		return column{f, "Ep", 6}
	case emitRating:
		return column{f, "Rating", 8}
	case emitLast:
		return column{f, "Last", 12}
	case emitStarted:
		return column{f, "Started", 12}
	case emitRewatch:
		return column{f, "RW", 4}
	case emitNotes:
		return column{f, "Notes", 24}
	}
	panic("unreachable: invalid emitField " + f) // validated by parseEmitFields
}

// cell returns a's text and style for column f.
func cell(a Anime, f emitField, wide bool) (string, tcell.Style) {
	switch f {
	case emitStatus:
		st := tcell.StyleDefault.Foreground(a.Status.Color())
		if wide {
			return a.Status.String(), st
		}
		return a.Status.Symbol(), st
	case emitTitle:
		return a.Title, tcell.StyleDefault
	case emitProgress:
		return progressLabel(a.Progress), tcell.StyleDefault
	case emitRating:
		return ratingLabel(a.Rating), tcell.StyleDefault
	case emitLast:
		return dateLabel(a.LastWatch()), tcell.StyleDefault
	case emitStarted:
		return dateLabel(a.StartedAt()), tcell.StyleDefault
	case emitRewatch:
		return strconv.Itoa(a.TotalRewatch()), tcell.StyleDefault
	case emitNotes:
		return a.NotesText(), tcell.StyleDefault
	}
	return "", tcell.StyleDefault
}

// matchSearch is a case-insensitive fuzzy match of every space-separated
// token of filter against a's title and notes, whether or not those columns
// are shown. A token starting with ' must match literally.
func matchSearch(a Anime, filter string) bool {
	haystack := strings.ToLower(a.Title + " " + a.NotesText())
	for _, token := range strings.Fields(strings.ToLower(filter)) {
		if literal, ok := strings.CutPrefix(token, "'"); ok && literal != "" {
			if !strings.Contains(haystack, literal) {
				return false
			}
			continue
		}
		if !fuzzyContains(haystack, token) {
			return false
		}
	}
	return true
}

// fuzzyContains reports whether needle's runes all appear in haystack, in
// order but not necessarily adjacent.
func fuzzyContains(haystack, needle string) bool {
	rest := []rune(needle)
	for _, r := range haystack {
		if len(rest) == 0 {
			break
		}
		if r == rest[0] {
			rest = rest[1:]
		}
	}
	return len(rest) == 0
}

// statusFilters cycles: no filter, then each status in turn.
var statusFilters = append([]*Status{nil}, statusPointers()...)

func statusPointers() []*Status {
	list := StatusList()
	out := make([]*Status, len(list))
	for i := range list {
		out[i] = &list[i]
	}
	return out
}

type listModel struct {
	entries []Anime // after status filter, airing filter and sort
	visible []Anime // entries matching the search
	cursor  int     // index into visible

	search    input
	searching bool // search input has focus

	filterIndex int
	sortIndex   int
	width       int
	pageSize    int
	// dates toggles the Ep/Rating columns for Last/Started/RW (watch
	// history), so that info is visible without opening Edit. See "v".
	dates bool
	// hideRecentAiring hides entries flagged actively releasing whose last
	// watch was under a week ago — those probably don't have a new episode
	// out yet, so they're just noise in a "what's next" pass. See "r".
	hideRecentAiring bool
	// emitFields, if non-nil, is a user-chosen exact set and order of columns
	// (via -emit) that overrides the default/dates column layout entirely.
	emitFields []emitField
}

func (l *listModel) reload(s *Store) {
	entries := s.Entries(statusFilters[l.filterIndex])
	if l.hideRecentAiring {
		now := time.Now()
		entries = slices.DeleteFunc(entries, func(a Anime) bool {
			return a.RecentlyWatchedWhileAiring(now)
		})
	}
	l.entries = sortEntries(entries, sortOptions[l.sortIndex].key)
	l.applySearch()
}

func (l *listModel) applySearch() {
	filter := l.search.value()
	l.visible = l.visible[:0]
	for _, a := range l.entries {
		if matchSearch(a, filter) {
			l.visible = append(l.visible, a)
		}
	}
	l.moveTo(l.cursor)
}

// moveTo puts the cursor on row i, clamped to the visible rows.
func (l *listModel) moveTo(i int) {
	l.cursor = max(0, min(i, len(l.visible)-1))
}

// listChromeRows is how many screen rows the list view uses besides table
// rows: the header line, the table's top border, column header and
// separator, its footer separator, footer and bottom border, the help line,
// and one line for a status message, error or confirmation prompt.
const listChromeRows = 9

func (l *listModel) resize(width, height int) {
	l.width = width
	l.pageSize = max(1, height-listChromeRows)
}

func (l listModel) selected() (Anime, bool) {
	if l.cursor < len(l.visible) {
		return l.visible[l.cursor], true
	}
	return Anime{}, false
}

// highlight moves the cursor to the visible row for title, if there is one.
func (l *listModel) highlight(title string) {
	for i, a := range l.visible {
		if title != "" && strings.EqualFold(a.Title, title) {
			l.cursor = i
			return
		}
	}
}

func progressLabel(p *int) string {
	if p == nil {
		return "–"
	}
	return strconv.Itoa(*p)
}

func ratingLabel(r *float32) string {
	if r == nil {
		return "–"
	}
	return fmt.Sprintf("%.1f", *r)
}

func dateLabel(t *time.Time) string {
	if t == nil {
		return "–"
	}
	return t.Format(DateDisplayFormat)
}

func (l listModel) headerLine() line {
	filterLabel := "all"
	if s := statusFilters[l.filterIndex]; s != nil {
		filterLabel = s.String()
	}
	h := line{{titleStyle, "anitui"}, {dimStyle, "  filter: " + filterLabel}}
	if l.hideRecentAiring {
		h = append(h, seg{dimStyle, "  hiding recent airing"})
	}
	switch {
	case len(l.entries) > 0:
		h = append(h, seg{dimStyle, fmt.Sprintf("  %d entries", len(l.entries))})
	case l.hideRecentAiring:
		h = append(h, seg{fieldLabelStyle, "  nothing to show — r to show recent airing, f to change filter"})
	case l.filterIndex != 0:
		h = append(h, seg{fieldLabelStyle, "  nothing to show — f to change filter"})
	default:
		h = append(h, seg{fieldLabelStyle, "  no entries yet — press a to add one"})
	}
	return h
}

// drawList draws the header, table and help line, returning the row after.
func (m *Model) drawList() int {
	l := &m.list
	wide := l.width >= narrowWidthThreshold
	cols := columnsFor(wide, l.dates, l.emitFields)

	widths := make([]int, len(cols))
	flex := l.width - len(cols) - 1
	for i, c := range cols {
		widths[i] = c.width
		flex -= c.width
	}
	for i, c := range cols {
		if c.width == 0 {
			widths[i] = max(1, flex)
		}
	}
	inner := len(cols) - 1
	for _, w := range widths {
		inner += w
	}

	border := func(y int, left, mid, right string) {
		var sb strings.Builder
		sb.WriteString(left)
		for i, w := range widths {
			if i > 0 {
				sb.WriteString(mid)
			}
			sb.WriteString(strings.Repeat("━", w))
		}
		sb.WriteString(right)
		m.put(0, y, m.width, tcell.StyleDefault, sb.String())
	}
	row := func(y int, rowStyle *tcell.Style, text func(i int) (string, tcell.Style)) {
		x := m.put(0, y, m.width, tcell.StyleDefault, "┃")
		for i, w := range widths {
			if i > 0 {
				x = m.put(x, y, m.width, tcell.StyleDefault, "┃")
			}
			s, st := text(i)
			if rowStyle != nil {
				st = *rowStyle
			}
			s = displaywidth.TruncateString(s, w, "…")
			s += strings.Repeat(" ", w-displaywidth.String(s))
			x = m.put(x, y, m.width, st, s)
		}
		m.put(x, y, m.width, tcell.StyleDefault, "┃")
	}

	m.drawLines(0, 0, []line{l.headerLine()})
	border(1, "┏", "┳", "┓")
	row(2, &tableHeaderStyle, func(i int) (string, tcell.Style) { return cols[i].title, tcell.StyleDefault })
	border(3, "┣", "╋", "┫")

	y := 4
	start := l.cursor / l.pageSize * l.pageSize
	for i := start; i < min(len(l.visible), start+l.pageSize); i++ {
		var rowStyle *tcell.Style
		if i == l.cursor {
			rowStyle = &tableHighlightStyle
		}
		row(y, rowStyle, func(c int) (string, tcell.Style) { return cell(l.visible[i], cols[c].field, wide) })
		y++
	}
	border(y, "┣", "┻", "┫")

	pages := max(1, (len(l.visible)+l.pageSize-1)/l.pageSize)
	footer := line{{tcell.StyleDefault, fmt.Sprintf("  %d/%d ", start/l.pageSize+1, pages)}}
	if l.searching || len(l.search.text) > 0 {
		footer = append(append(line{{tcell.StyleDefault, "/"}}, l.search.segs(tcell.StyleDefault, l.searching)...), footer...)
	}
	m.put(0, y+1, m.width, tcell.StyleDefault, "┃"+strings.Repeat(" ", inner)+"┃")
	m.drawLinesIn(max(1, inner+1-footer.width()), y+1, inner+1, []line{footer})
	m.put(0, y+2, m.width, tcell.StyleDefault, "┗"+strings.Repeat("━", inner)+"┛")

	// Kept to one line even on narrow terminals: a wrapped help line throws
	// off the page-size math in resize, which assumes a fixed number of
	// chrome rows. The full list lives in the "?" popup.
	helpText := "a add  e edit  d delete  p play  space status  f filter  s sort  / search  ? help  q quit"
	if l.width < narrowWidthThreshold {
		helpText = "a add  e edit  p play  / search  ? help  q quit"
	}
	return m.drawLines(0, y+3, []line{{{helpStyle, helpText}}})
}

func (m *Model) updateList(k string) {
	m.status, m.err = "", nil
	l := &m.list

	if l.searching {
		switch k {
		case "enter", "esc":
			l.searching = false
		default:
			before := l.search.value()
			if l.search.handle(k) && l.search.value() != before {
				l.cursor = 0
				l.applySearch()
			}
		}
		return
	}

	switch k {
	case "q":
		m.quit = true
	case "a":
		m.mode = modeForm
		m.form = newForm(m.store.DefaultEntry(), true)
	case "enter", "e":
		if entry, ok := l.selected(); ok {
			m.mode = modeForm
			m.form = newForm(entry, false)
		}
	case "d":
		if entry, ok := l.selected(); ok {
			m.mode = modeConfirmDelete
			m.confirmTitle = entry.Title
		}
	case "p":
		if entry, ok := l.selected(); ok {
			m.mode = modePlayPrompt
			m.play = newPlayPromptModel(entry)
		}
	case "space":
		if entry, ok := l.selected(); ok {
			m.mode = modeSelectStatus
			m.selectStatus = newSelectStatusModel(entry)
		}
	case "f":
		m.mode = modeFilterStatus
		m.filterStatus = filterStatusModel{cursor: l.filterIndex}
	case "v":
		l.dates = !l.dates
	case "r":
		l.hideRecentAiring = !l.hideRecentAiring
		m.refreshList()
	case "i":
		if entry, ok := l.selected(); ok {
			m.mode = modeInfo
			m.info = entry
		}
	case "s":
		m.mode = modeSort
		m.sort = sortModel{cursor: l.sortIndex}
	case "t":
		m.mode = modeStats
	case "?":
		m.mode = modeHelp
	case "u":
		undone, err := m.store.Undo()
		switch {
		case err != nil:
			m.err = fmt.Errorf("undo: %w", err)
		case undone:
			m.status = "undone"
			m.refreshList()
		default:
			m.status = "nothing to undo"
		}
	case "/":
		l.searching = true
	case "esc":
		l.search.set("")
		l.applySearch()
	case "j", "down":
		if l.cursor++; l.cursor >= len(l.visible) {
			l.cursor = 0
		}
	case "k", "up":
		if l.cursor--; l.cursor < 0 {
			l.cursor = len(l.visible) - 1
		}
		l.moveTo(l.cursor)
	case "ctrl+d":
		l.moveTo(l.cursor + max(1, l.pageSize/2))
	case "ctrl+u":
		l.moveTo(l.cursor - max(1, l.pageSize/2))
	case "right", "pgdown", "ctrl+f":
		l.moveTo(min(len(l.visible)-1, (l.cursor/l.pageSize+1)*l.pageSize))
	case "left", "pgup", "ctrl+b":
		l.moveTo((l.cursor/l.pageSize - 1) * l.pageSize)
	case "g", "home":
		l.moveTo(0)
	case "G", "end":
		l.moveTo(len(l.visible) - 1)
	}
}
