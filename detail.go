package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"
)

// detailLines describes a in full, wrapped to width: shown in the side pane
// on wide terminals, or the "i" popup otherwise.
func detailLines(a Anime, width int) []line {
	now := time.Now()
	var ls []line
	for _, t := range wrap(a.Title, width) {
		ls = append(ls, line{{titleStyle, t}})
	}
	st := line{{tcell.StyleDefault.Foreground(a.Status.Color()), a.Status.Symbol() + " " + a.Status.String()}}
	if a.ActivelyReleasing() {
		st = append(st, seg{dimStyle, " · "}, seg{fieldWarnStyle, "airing"})
	}
	ls = append(ls, st, nil)

	field := func(label string, value ...seg) {
		ls = append(ls, append(line{{labelStyle, fmt.Sprintf("%-10s", label)}}, value...))
	}
	field("episode", seg{valueStyle, progressLabel(a.Progress)})
	field("rating", seg{ratingStyle, ratingLabel(a.Rating)})
	when := func(t *time.Time) []seg {
		if t == nil {
			return []seg{{dimStyle, "–"}}
		}
		return []seg{{valueStyle, dateLabel(t)}, {dimStyle, "  " + relativeDate(t, now)}}
	}
	field("started", when(a.StartedAt())...)
	field("last", when(a.LastWatch())...)
	if a.Status == StatusCompleted {
		field("finished", when(a.FinishedAt())...)
	}
	if n := a.TotalRewatch(); n > 0 {
		field("rewatched", seg{valueStyle, fmt.Sprintf("%d×", n)})
	}
	if a.ActivelyReleasing() {
		switch next := a.NextExpectedRelease(); {
		case next == nil:
			field("next ep", seg{dimStyle, "unknown (needs more history)"})
		case next.After(now):
			field("next ep", seg{valueStyle, "~" + dateLabel(next)}, seg{dimStyle, "  " + relativeDate(next, now)})
		default:
			field("next ep", seg{okStyle, "probably out"}, seg{dimStyle, "  ~" + dateLabel(next)})
		}
	}

	if notes := a.NotesText(); notes != "" {
		ls = append(ls, nil)
		for _, n := range wrap(notes, width) {
			ls = append(ls, line{{valueStyle, n}})
		}
	}

	if len(a.WatchSessions) > 0 {
		ls = append(ls, nil, line{{labelStyle, "history"}})
		for i, session := range a.WatchSessions {
			label := "watch"
			if i > 0 {
				label = fmt.Sprintf("rewatch %d", i)
			}
			span := "–"
			if len(session) > 0 {
				first, last := session[0], session[len(session)-1]
				span = first.Format(DateDisplayFormat)
				if !last.Equal(first) {
					span += " → " + last.Format(DateDisplayFormat)
				}
			}
			ls = append(ls, line{
				{dimStyle, fmt.Sprintf("  %-10s", label)},
				{valueStyle, span},
				{dimStyle, fmt.Sprintf("  %d %s", len(session), plural(len(session), "day"))},
			})
		}
	}
	return ls
}

func plural(n int, word string) string {
	switch {
	case n == 1:
		return word
	case strings.HasSuffix(word, "ch"):
		return word + "es"
	default:
		return word + "s"
	}
}
