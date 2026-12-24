package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"
)

// field renders a "label value" line for the info and stats views.
func field(label, value string) line {
	return line{{fieldLabelStyle, label}, {fieldValueStyle, value}}
}

// infoLines is the read-only detail view ("i"). Any key closes it — it
// exists purely to look, not to edit.
func infoLines(a Anime) []line {
	ls := []line{
		{{titleStyle, a.Title}},
		nil,
		{{fieldLabelStyle, "status:   "}, {tcell.StyleDefault.Foreground(a.Status.Color()), a.Status.Symbol() + " " + a.Status.String()}},
	}
	if a.ActivelyReleasing() {
		ls = append(ls, field("releasing:", "yes"))
		next := a.NextExpectedRelease()
		switch {
		case next == nil:
			ls = append(ls, line{{fieldLabelStyle, "next ep:  "}, {dimStyle, "not enough watch history to estimate"}})
		case next.After(time.Now()):
			ls = append(ls, append(field("next ep:  ", "~"+dateLabel(next)), seg{dimStyle, " (estimated from watch history, not a confirmed air date)"}))
		default:
			ls = append(ls, append(field("next ep:  ", "likely already out"), seg{dimStyle, " (estimated " + dateLabel(next) + ")"}))
		}
	}
	ls = append(ls,
		field("progress: ", "ep "+progressLabel(a.Progress)),
		field("rating:   ", ratingLabel(a.Rating)),
		field("started:  ", dateLabel(a.StartedAt())),
		field("last:     ", dateLabel(a.LastWatch())),
		field("finished: ", dateLabel(a.FinishedAt())),
		field("rewatches:", fmt.Sprint(a.TotalRewatch())),
		nil,
		line{{fieldLabelStyle, "watch history:"}},
	)
	if len(a.WatchSessions) == 0 {
		ls = append(ls, line{{dimStyle, "  (none)"}})
	}
	for i, session := range a.WatchSessions {
		label := fmt.Sprintf("  watch %d:", i+1)
		if i > 0 {
			label = fmt.Sprintf("  rewatch %d:", i)
		}
		dates := make([]string, len(session))
		for j, d := range session {
			dates[j] = d.Format(DateDisplayFormat)
		}
		ls = append(ls, line{{fieldValueStyle, label + " " + strings.Join(dates, ", ")}})
	}
	if notes := a.NotesText(); notes != "" {
		ls = append(ls, nil, line{{fieldLabelStyle, "notes:"}}, line{{dimStyle, "  " + notes}})
	}
	return append(ls, nil, line{{helpStyle, "any key to close"}})
}
