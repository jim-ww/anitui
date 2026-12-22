package main

import (
	"testing"

	"github.com/evertras/bubble-table/table"
)

func TestSearchRow(t *testing.T) {
	row := table.NewRow(table.RowData{colTitle: "Cowboy Bebop", colNotes: "space western"})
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
		if got := searchRow(table.FilterFuncInput{Row: row, Filter: tt.filter}); got != tt.want {
			t.Errorf("searchRow(%q) = %v, want %v", tt.filter, got, tt.want)
		}
	}
}
