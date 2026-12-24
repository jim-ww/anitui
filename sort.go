package main

import (
	"slices"
	"strings"
	"time"
)

type sortKey int

const (
	sortAdded sortKey = iota
	sortLastWatch
	sortStarted
	sortCompleted
	sortRating
	sortTitle
)

var sortOptions = []struct {
	key   sortKey
	label string
}{
	{sortAdded, "Added"},
	{sortLastWatch, "Last watch"},
	{sortStarted, "Started"},
	{sortCompleted, "Completed"},
	{sortRating, "Rating"},
	{sortTitle, "Title"},
}

// sortEntries returns a sorted copy of entries; it never mutates entries.
// Dates and ratings sort with the most-recent/highest first and missing
// values pushed to the end; title sorts alphabetically. Added keeps the
// insertion order entries already came in, and ties under any other key keep
// it too.
func sortEntries(entries []Anime, key sortKey) []Anime {
	sorted := slices.Clone(entries)
	switch key {
	case sortLastWatch:
		sortByDateDesc(sorted, Anime.LastWatch)
	case sortStarted:
		sortByDateDesc(sorted, Anime.StartedAt)
	case sortCompleted:
		sortByDateDesc(sorted, Anime.FinishedAt)
	case sortRating:
		slices.SortStableFunc(sorted, func(a, b Anime) int {
			return compareRatingDesc(a.Rating, b.Rating)
		})
	case sortTitle:
		slices.SortStableFunc(sorted, func(a, b Anime) int {
			return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		})
	}
	return sorted
}

func sortByDateDesc(entries []Anime, get func(Anime) *time.Time) {
	slices.SortStableFunc(entries, func(a, b Anime) int {
		da, db := get(a), get(b)
		switch {
		case da == nil && db == nil:
			return 0
		case da == nil:
			return 1
		case db == nil:
			return -1
		default:
			return db.Compare(*da)
		}
	})
}

func compareRatingDesc(a, b *float32) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case *a < *b:
		return 1
	case *a > *b:
		return -1
	default:
		return 0
	}
}

// sortModel is a popup for picking how the list is ordered.
type sortModel struct {
	cursor int
}

func (m *Model) updateSort(k string) {
	if m.pick(k, &m.sort.cursor, len(sortOptions)) {
		m.list.sortIndex = m.sort.cursor
		m.refreshList()
	}
}

func (s sortModel) lines() []line {
	ls := []line{{{titleStyle, "Sort by"}}}
	for i, opt := range sortOptions {
		style := fieldLabelStyle
		if i == s.cursor {
			style = pickStyle(fg(1), true)
		}
		ls = append(ls, line{{style, "  " + opt.label}})
	}
	return append(ls, line{{helpStyle, "↑/↓ move  enter apply  esc cancel"}})
}
