package main

import "testing"

func TestMatchSearch(t *testing.T) {
	a := Anime{Title: "Cowboy Bebop", Notes: "space western"}
	tests := []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"cbb", true},
		{"BEBOP", true},
		{"bebop western", true},
		{"wstrn", true},
		{"'wstrn", false},
		{"'space west", true},
		{"xyz", false},
		{"bebop xyz", false},
	}
	for _, tt := range tests {
		if got := matchSearch(a, tt.filter); got != tt.want {
			t.Errorf("matchSearch(%q) = %v, want %v", tt.filter, got, tt.want)
		}
	}
}
