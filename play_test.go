package main

import (
	"path/filepath"
	"testing"
)

func testModel(t *testing.T, a Anime) *Model {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "anime.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(a); err != nil {
		t.Fatal(err)
	}
	return newModel(s, 0, 0, false, false, nil, false)
}

func wantProgress(t *testing.T, m *Model, title string, want int) {
	t.Helper()
	a, err := m.store.FindByTitle(title)
	if err != nil {
		t.Fatal(err)
	}
	if a.Progress == nil || *a.Progress != want {
		t.Errorf("progress = %s, want %d", progressLabel(a.Progress), want)
	}
}

func TestRecordEpisodeProgress(t *testing.T) {
	tests := []struct {
		name     string
		status   Status
		ep, want int
	}{
		{"next episode", StatusWatching, 13, 13},
		{"earlier episode", StatusWatching, 3, 12},
		{"completed", StatusCompleted, 1, 1},
		{"rewatching", StatusRewatching, 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(t, Anime{Title: "X", Progress: ptr(12), Status: tt.status})
			if err := m.recordEpisode("X", tt.ep); err != nil {
				t.Fatal(err)
			}
			wantProgress(t, m, "X", tt.want)
		})
	}
}
