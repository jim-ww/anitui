package main

import (
	"errors"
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

func TestWatchedPrompt(t *testing.T) {
	newTest := func(t *testing.T) *Model {
		return testModel(t, Anime{Title: "X", Progress: ptr(4), Status: StatusWatching})
	}
	t.Run("adjusted", func(t *testing.T) {
		m := newTest(t)
		m.handlePlayFinished("X", 5, nil)
		wantProgress(t, m, "X", 4)
		m.handleKey("right")
		m.handleKey("right")
		m.handleKey("enter")
		wantProgress(t, m, "X", 7)
	})
	t.Run("skipped", func(t *testing.T) {
		m := newTest(t)
		m.handlePlayFinished("X", 5, nil)
		m.handleKey("esc")
		wantProgress(t, m, "X", 4)
		if m.mode != modeList {
			t.Errorf("mode = %v, want list", m.mode)
		}
	})
	t.Run("failed", func(t *testing.T) {
		m := newTest(t)
		m.handlePlayFinished("X", 5, errors.New("exit status 1"))
		if m.mode != modeList || m.err == nil {
			t.Errorf("mode = %v, err = %v, want list with an error", m.mode, m.err)
		}
	})
	t.Run("waits for the form", func(t *testing.T) {
		m := newTest(t)
		m.handleKey("e")
		m.handlePlayFinished("X", 5, nil)
		if m.mode != modeForm {
			t.Fatalf("mode = %v, want form", m.mode)
		}
		m.handleKey("esc")
		m.promptWatched()
		if m.mode != modeWatchedPrompt {
			t.Errorf("mode = %v, want watched prompt", m.mode)
		}
	})
}
