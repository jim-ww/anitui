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

const (
	// narrowWidth is the terminal width below which the status bar shows
	// fewer key hints and header tabs fall back to symbols.
	narrowWidth = 90
	// detailPaneWidth is the terminal width from which the selected entry's
	// details are shown in a side pane.
	detailPaneWidth = 110
	// listTop is the first screen row of the list, below the tab header and
	// column titles.
	listTop = 2
)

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

// column is one list column; width 0 means it takes up the remaining space.
type column struct {
	field emitField
	title string
	width int
	right bool
}

// columnsFor builds the list's columns. With emit set (via -emit), exactly
// those columns are shown, in that order. Otherwise dates switches from the
// progress/rating/last-watched columns to watch-history ones.
func columnsFor(dates bool, emit []emitField) []column {
	if emit == nil {
		emit = []emitField{emitStatus, emitTitle, emitProgress, emitRating, emitLast}
		if dates {
			emit = []emitField{emitStatus, emitTitle, emitStarted, emitLast, emitRewatch}
		}
	}
	cols := make([]column, len(emit))
	for i, f := range emit {
		cols[i] = columnFor(f, dates)
	}
	return cols
}

func columnFor(f emitField, dates bool) column {
	switch f {
	case emitStatus:
		return column{f, "", 1, false}
	case emitTitle:
		return column{f, "Title", 0, false}
	case emitProgress:
		return column{f, "Ep", 4, true}
	case emitRating:
		return column{f, "Rating", 6, true}
	case emitLast:
		if dates {
			return column{f, "Last", 10, false}
		}
		return column{f, "Last watched", 12, false}
	case emitStarted:
		return column{f, "Started", 10, false}
	case emitRewatch:
		return column{f, "RW", 3, true}
	case emitNotes:
		return column{f, "Notes", 24, false}
	}
	panic("unreachable: invalid emitField " + f) // validated by parseEmitFields
}

// cell returns a's text and style for column f. dates shows absolute dates
// rather than relative ones.
func cell(a Anime, f emitField, dates bool, now time.Time) (string, tcell.Style) {
	switch f {
	case emitStatus:
		return a.Status.Symbol(), tcell.StyleDefault.Foreground(a.Status.Color())
	case emitTitle:
		return a.Title, tcell.StyleDefault
	case emitProgress:
		return progressLabel(a.Progress), tcell.StyleDefault
	case emitRating:
		return ratingLabel(a.Rating), ratingStyle
	case emitLast:
		if dates {
			return dateLabel(a.LastWatch()), dimStyle
		}
		return relativeDate(a.LastWatch(), now), dimStyle
	case emitStarted:
		return dateLabel(a.StartedAt()), dimStyle
	case emitRewatch:
		return strconv.Itoa(a.TotalRewatch()), dimStyle
	case emitNotes:
		return a.NotesText(), dimStyle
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

// statusFilters are the header tabs: everything, then each status.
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
	counts  map[Status]int
	total   int

	cursor int // index into visible
	offset int // first visible row shown
	height int // rows the list had when last drawn

	search    input
	searching bool // search input has focus

	filterIndex int
	sortIndex   int
	// dates switches to watch-history columns with absolute dates. See "v".
	dates bool
	// hideRecentAiring hides entries flagged actively releasing whose next
	// episode probably isn't out yet. See "r".
	hideRecentAiring bool
	// emitFields, if non-nil, is a user-chosen exact set and order of columns
	// (via -emit) that overrides the default/dates column layout entirely.
	emitFields []emitField
	hideDetail bool
}

func (l *listModel) reload(s *Store) {
	now := time.Now()
	visible := func(a Anime) bool { return l.hideRecentAiring && a.RecentlyWatchedWhileAiring(now) }

	all := slices.DeleteFunc(s.Entries(nil), visible)
	l.counts = make(map[Status]int)
	for _, a := range all {
		l.counts[a.Status]++
	}
	l.total = len(all)

	entries := slices.DeleteFunc(s.Entries(statusFilters[l.filterIndex]), visible)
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

// scroll adjusts offset so the cursor stays on screen with some context.
func (l *listModel) scroll() {
	margin := min(3, (l.height-1)/2)
	if l.cursor < l.offset+margin {
		l.offset = l.cursor - margin
	}
	if l.cursor > l.offset+l.height-1-margin {
		l.offset = l.cursor - l.height + 1 + margin
	}
	l.offset = max(0, min(l.offset, len(l.visible)-l.height))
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

// relativeDate describes t relative to now, e.g. "today" or "3w ago".
func relativeDate(t *time.Time, now time.Time) string {
	if t == nil {
		return "–"
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	days := int(day(now).Sub(day(*t)).Hours() / 24)
	switch {
	case days < 0:
		return "in " + strconv.Itoa(-days) + "d"
	case days == 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 14:
		return strconv.Itoa(days) + "d ago"
	case days < 60:
		return strconv.Itoa(days/7) + "w ago"
	case days < 365:
		return strconv.Itoa(days/30) + "mo ago"
	default:
		return strconv.Itoa(days/365) + "y ago"
	}
}

func filterLabel(i int, short bool) string {
	s := statusFilters[i]
	switch {
	case s == nil:
		return "All"
	case short:
		return s.Symbol()
	case *s == StatusPlanToWatch:
		return "Planned"
	default:
		return strings.ToUpper(s.String()[:1]) + s.String()[1:]
	}
}

// drawHeader draws the brand, status tabs with counts, and view state.
func (m *Model) drawHeader() {
	l := &m.list
	right := line{{dimStyle, "sort: " + strings.ToLower(sortOptions[l.sortIndex].label)}}
	if l.hideRecentAiring {
		right = append(line{{fieldWarnStyle, "airing hidden"}, {dimStyle, " · "}}, right...)
	}
	x := m.put(0, 0, m.width, brandStyle, " anitui ") + 1

	tabs := func(short bool) []line {
		out := make([]line, len(statusFilters))
		for i, s := range statusFilters {
			n := l.total
			st := tcell.StyleDefault
			if s != nil {
				n = l.counts[*s]
				st = st.Foreground(s.Color())
			}
			label, count := " "+filterLabel(i, short)+" ", strconv.Itoa(n)+" "
			if i == l.filterIndex {
				out[i] = line{{st.Reverse(true).Bold(true), label + count}}
			} else {
				out[i] = line{{st, label}, {dimStyle, count}}
			}
		}
		return out
	}
	width := func(ls []line) int {
		w := 0
		for _, t := range ls {
			w += t.width()
		}
		return w
	}
	ts := tabs(false)
	if x+width(ts)+right.width()+2 > m.width {
		ts = tabs(true)
	}
	m.tabHits = m.tabHits[:0]
	for i, t := range ts {
		x0 := x
		x = m.drawLine(x, 0, m.width, t)
		m.tabHits = append(m.tabHits, tabHit{x0, x, i})
	}
	if rx := m.width - right.width() - 1; rx > x+1 {
		m.drawLine(rx, 0, m.width, right)
	}
}

// drawList draws the header, the entry list, the detail pane and the search
// bar: everything but the status bar.
func (m *Model) drawList() {
	l := &m.list
	m.drawHeader()

	bottom := m.height - 1 // status bar
	if l.searching || len(l.search.text) > 0 {
		bottom--
		y := bottom
		x := m.put(1, y, m.width, keyStyle, "/ ")
		x = m.drawLine(x, y, m.width, l.search.segs(tcell.StyleDefault, l.searching, m.width-x-16))
		x = m.put(x+2, y, m.width, dimStyle, fmt.Sprintf("%d %s", len(l.visible), plural(len(l.visible), "match")))
		if !l.searching {
			m.drawLine(x+2, y, m.width, hints("esc", "clear", "/", "edit"))
		}
	}

	listW := m.width
	if m.width >= detailPaneWidth && !l.hideDetail {
		paneW := max(36, min(56, m.width*2/5))
		listW = m.width - paneW - 1
		for y := 1; y < bottom; y++ {
			m.put(listW, y, m.width, borderStyle, "│")
		}
		if a, ok := l.selected(); ok {
			m.drawLines(listW+2, 1, m.width-1, bottom, detailLines(a, paneW-3))
		}
	}

	l.height = max(1, bottom-listTop)
	l.scroll()
	cols := columnsFor(l.dates, l.emitFields)
	widths := make([]int, len(cols))
	flex := listW - 2 - 2*(len(cols)-1) - 1
	for i, c := range cols {
		widths[i] = c.width
		flex -= c.width
	}
	for i, c := range cols {
		if c.width == 0 {
			widths[i] = max(4, flex)
		}
	}
	drawRow := func(y int, text func(i int) (string, tcell.Style), base tcell.Style, bold bool) {
		x := 2
		for i, c := range cols {
			s, st := text(i)
			st = st.Background(base.GetBackground())
			if bold {
				st = st.Bold(true)
			}
			s = displaywidth.TruncateString(s, widths[i], "…")
			pad := strings.Repeat(" ", max(0, widths[i]-displaywidth.String(s)))
			if c.right {
				s = pad + s
			} else {
				s += pad
			}
			x = m.put(x, y, listW, st, s)
			if i < len(cols)-1 {
				x = m.put(x, y, listW, base, "  ")
			}
		}
	}
	drawRow(1, func(i int) (string, tcell.Style) { return cols[i].title, dimStyle }, tcell.StyleDefault, false)

	now := time.Now()
	for row := 0; row < l.height && l.offset+row < len(l.visible); row++ {
		i, y := l.offset+row, listTop+row
		base, bold := tcell.StyleDefault, false
		if i == l.cursor {
			base, bold = tcell.StyleDefault.Background(selectedBg), true
			m.scr.FillArea(0, y, listW, 1, ' ', base)
			m.put(0, y, listW, keyStyle.Background(selectedBg), "▌")
		}
		a := l.visible[i]
		drawRow(y, func(c int) (string, tcell.Style) { return cell(a, cols[c].field, l.dates, now) }, base, bold)
	}

	if len(l.visible) == 0 {
		m.drawLines(2, listTop+1, listW, bottom, l.emptyMessage())
	}
}

func (l listModel) emptyMessage() []line {
	switch {
	case len(l.entries) > 0:
		return []line{hints("esc", "clear the search")}
	case l.total == 0 && !l.hideRecentAiring:
		return []line{{{titleStyle, "Your list is empty."}}, nil, hints("a", "add your first anime")}
	case l.hideRecentAiring:
		return []line{{{dimStyle, "Nothing to show here."}}, nil, hints("r", "show airing shows without a new episode", "←/→", "switch tab")}
	default:
		return []line{{{dimStyle, "Nothing here."}}, nil, hints("←/→", "switch tab", "a", "add anime")}
	}
}

func (m *Model) setFilter(i int) {
	m.list.filterIndex = (i + len(statusFilters)) % len(statusFilters)
	m.refreshList()
}

func (m *Model) updateList(k string) {
	m.status, m.err = "", nil
	l := &m.list

	if l.searching {
		switch k {
		case "enter", "down", "up":
			l.searching = false
		case "esc":
			l.searching = false
			l.search.set("")
			l.applySearch()
		default:
			before := l.search.value()
			if l.search.handle(k) && l.search.value() != before {
				l.cursor = 0
				l.applySearch()
			}
		}
		return
	}

	if len(k) == 1 && k[0] >= '1' && int(k[0]-'1') < len(statusFilters) {
		m.setFilter(int(k[0] - '1'))
		return
	}

	entry, hasEntry := l.selected()
	switch k {
	case "q":
		m.quit = true
	case "a":
		m.mode = modeForm
		m.form = newForm(m.store.DefaultEntry(), true)
	case "enter", "e":
		if hasEntry {
			m.mode = modeForm
			m.form = newForm(entry, false)
		}
	case "d", "delete":
		if hasEntry {
			m.mode = modeConfirmDelete
			m.confirmTitle = entry.Title
		}
	case "p":
		if hasEntry {
			m.mode = modePlayPrompt
			m.play = newPlayPromptModel(entry)
		}
	case "+", "=":
		if hasEntry {
			m.watched(entry)
		}
	case "-":
		if hasEntry {
			m.unwatched(entry)
		}
	case "space":
		if hasEntry {
			m.mode = modeSelectStatus
			m.selectStatus = newSelectStatusModel(entry)
		}
	case "l", "right", "tab", "f":
		m.setFilter(l.filterIndex + 1)
	case "h", "left", "shift+tab", "F":
		m.setFilter(l.filterIndex - 1)
	case "v":
		l.dates = !l.dates
	case "r":
		l.hideRecentAiring = !l.hideRecentAiring
		m.refreshList()
	case "i":
		if m.width >= detailPaneWidth {
			l.hideDetail = !l.hideDetail
		} else if hasEntry {
			m.mode = modeInfo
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
		l.moveTo(l.cursor + 1)
	case "k", "up":
		l.moveTo(l.cursor - 1)
	case "ctrl+d":
		l.moveTo(l.cursor + max(1, l.height/2))
	case "ctrl+u":
		l.moveTo(l.cursor - max(1, l.height/2))
	case "pgdown", "ctrl+f":
		l.moveTo(l.cursor + l.height)
	case "pgup", "ctrl+b":
		l.moveTo(l.cursor - l.height)
	case "g", "home":
		l.moveTo(0)
	case "G", "end":
		l.moveTo(len(l.visible) - 1)
	}
}
