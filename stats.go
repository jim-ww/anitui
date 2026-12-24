package main

import (
	"fmt"
	"slices"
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

	ls := []line{
		{{titleStyle, "Stats"}},
		nil,
		field("total:      ", fmt.Sprint(len(entries))),
	}
	for _, s := range StatusList() {
		if counts[s] > 0 {
			ls = append(ls, field(fmt.Sprintf("%-12s", s.String()+":"), fmt.Sprint(counts[s])))
		}
	}
	avgRating := "–"
	if ratedCount > 0 {
		avgRating = fmt.Sprintf("%.2f (%d rated)", ratingSum/float64(ratedCount), ratedCount)
	}
	ls = append(ls,
		nil,
		field("episodes:   ", fmt.Sprint(totalEpisodes)),
		field("time watched:", fmt.Sprintf("~%.1fh", float64(totalEpisodes*avgEpisodeMinutes)/60)),
		field("rewatches:  ", fmt.Sprint(totalRewatches)),
		field("avg rating: ", avgRating),
	)
	if favorites := topFavorites(entries, 5); len(favorites) > 0 {
		ls = append(ls, nil, line{{fieldLabelStyle, "top favorites:"}})
		for i, a := range favorites {
			ls = append(ls, line{{fieldValueStyle, fmt.Sprintf("  %d. %s (%.1f, %dx rewatch)", i+1, a.Title, *a.Rating, a.TotalRewatch())}})
		}
	}
	return append(ls, nil, line{{helpStyle, "any key to close"}})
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
