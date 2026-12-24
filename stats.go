package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v3"
)

// avgEpisodeMinutes is a rough average episode length, used only to turn
// episode counts into an approximate watch-time estimate.
const avgEpisodeMinutes = 20

// statsLines summarizes the full library (ignoring the current status
// filter): a count per status, total episodes watched, average rating, and
// total rewatches.
func statsLines(entries []Anime) []line {
	counts := make(map[Status]int)
	totalEpisodes := 0
	totalRewatches := 0
	var ratingSum float64
	ratedCount := 0

	for _, a := range entries {
		counts[a.Status]++
		if a.Progress != nil {
			totalEpisodes += *a.Progress
		}
		totalRewatches += a.TotalRewatch()
		if a.Rating != nil {
			ratingSum += float64(*a.Rating)
			ratedCount++
		}
	}

	maxCount := 1
	for _, n := range counts {
		maxCount = max(maxCount, n)
	}
	row := func(label string, value ...seg) line {
		return append(line{{labelStyle, fmt.Sprintf("%-14s", label)}}, value...)
	}
	ls := []line{row("total", seg{valueStyle.Bold(true), fmt.Sprint(len(entries))}), nil}
	for _, s := range StatusList() {
		st := tcell.StyleDefault.Foreground(s.Color())
		bar := strings.Repeat("█", counts[s]*20/maxCount)
		if counts[s] > 0 && bar == "" {
			bar = "▏"
		}
		ls = append(ls, line{
			{st, s.Symbol() + " "},
			{valueStyle, fmt.Sprintf("%-14s%4d  ", s.String(), counts[s])},
			{st, bar},
		})
	}
	avgRating := "–"
	if ratedCount > 0 {
		avgRating = fmt.Sprintf("%.2f", ratingSum/float64(ratedCount))
	}
	ls = append(ls,
		nil,
		row("episodes", seg{valueStyle, fmt.Sprint(totalEpisodes)}, seg{dimStyle, fmt.Sprintf("  ~%.0fh", float64(totalEpisodes*avgEpisodeMinutes)/60)}),
		row("rewatches", seg{valueStyle, fmt.Sprint(totalRewatches)}),
		row("avg rating", seg{ratingStyle, avgRating}, seg{dimStyle, fmt.Sprintf("  %d rated", ratedCount)}),
	)
	if favorites := topFavorites(entries, 5); len(favorites) > 0 {
		ls = append(ls, nil, line{{labelStyle, "favorites"}})
		for _, a := range favorites {
			l := line{{ratingStyle, fmt.Sprintf("  %4.1f  ", *a.Rating)}, {valueStyle, a.Title}}
			if n := a.TotalRewatch(); n > 0 {
				l = append(l, seg{dimStyle, fmt.Sprintf("  %d× rewatched", n)})
			}
			ls = append(ls, l)
		}
	}
	return append(ls, nil, line{{dimStyle, "any key to close"}})
}

// topFavorites returns the n highest-rated entries, ranked by rating first
// and total rewatches as a tiebreaker; unrated entries never qualify.
func topFavorites(entries []Anime, n int) []Anime {
	rated := make([]Anime, 0, len(entries))
	for _, a := range entries {
		if a.Rating != nil {
			rated = append(rated, a)
		}
	}
	slices.SortFunc(rated, func(a, b Anime) int {
		if c := compareRatingDesc(a.Rating, b.Rating); c != 0 {
			return c
		}
		return b.TotalRewatch() - a.TotalRewatch()
	})
	if len(rated) > n {
		rated = rated[:n]
	}
	return rated
}
