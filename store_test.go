package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestOpenMissingFileIsEmpty(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "anime.csv"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	if got := s.Entries(nil); len(got) != 0 {
		t.Errorf("Entries() = %v, want empty", got)
	}
}

func TestAddFindUpdateDelete(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "anime.csv"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}

	if _, err := s.Add(Anime{Title: "Cowboy Bebop"}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if _, err := s.Add(Anime{Title: "cowboy bebop"}); err == nil {
		t.Error("Add() with duplicate title (case-insensitive) should fail")
	}
	if _, err := s.Add(Anime{}); !errors.Is(err, ErrEmptyTitle) {
		t.Errorf("Add() with empty title error = %v, want %v", err, ErrEmptyTitle)
	}

	found, err := s.FindByTitle("COWBOY BEBOP")
	if err != nil {
		t.Fatalf("FindByTitle() error = %v", err)
	}
	if found.Title != "Cowboy Bebop" {
		t.Errorf("FindByTitle() = %q, want %q", found.Title, "Cowboy Bebop")
	}

	updated, err := s.Update("Cowboy Bebop", Anime{Title: "Cowboy Bebop", Progress: ptr(26)})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Progress == nil || *updated.Progress != 26 {
		t.Errorf("Update() progress = %v, want 26", updated.Progress)
	}

	if _, err := s.Update("no such title", Anime{Title: "x"}); !errors.Is(err, ErrTitleNotFound) {
		t.Errorf("Update() missing title error = %v, want %v", err, ErrTitleNotFound)
	}

	if _, err := s.Add(Anime{Title: "Trigun"}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if _, err := s.Update("Trigun", Anime{Title: "cowboy bebop"}); !errors.Is(err, ErrTitleAlreadyExists) {
		t.Errorf("Update() renaming onto existing title error = %v, want %v", err, ErrTitleAlreadyExists)
	}
	if _, err := s.Update("Trigun", Anime{Title: "TRIGUN"}); err != nil {
		t.Errorf("Update() changing only title case error = %v", err)
	}

	if err := s.Delete("Cowboy Bebop"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := s.FindByTitle("Cowboy Bebop"); !errors.Is(err, ErrTitleNotFound) {
		t.Errorf("FindByTitle() after delete error = %v, want %v", err, ErrTitleNotFound)
	}
}

func TestEntriesFilterByStatus(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "anime.csv"), WithDefaultStatus(StatusWatching))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	if _, err := s.Add(Anime{Title: "A", Status: StatusWatching}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(Anime{Title: "B", Status: StatusCompleted}); err != nil {
		t.Fatal(err)
	}

	watching := StatusWatching
	got := s.Entries(&watching)
	if len(got) != 1 || got[0].Title != "A" {
		t.Errorf("Entries(watching) = %v, want [A]", got)
	}

	if got := s.Entries(nil); len(got) != 2 {
		t.Errorf("Entries(nil) = %v, want 2 entries", got)
	}
}

func TestSaveReloadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}

	day := func(s string) time.Time {
		t, err := time.Parse(dateLayout, s)
		if err != nil {
			panic(err)
		}
		return t
	}
	rating := float32(9.5)
	want := Anime{
		Title:    "Cowboy Bebop",
		Progress: ptr(26),
		Status:   StatusRewatching,
		WatchSessions: [][]time.Time{
			{day("2025-01-07"), day("2025-01-08")},
			{day("2026-03-01"), day("2026-03-05")},
		},
		Rating: &rating,
		Notes:  "great show",
	}
	if _, err := s.Add(want); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	reloaded, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen OpenStore() error = %v", err)
	}
	got, err := reloaded.FindByTitle("Cowboy Bebop")
	if err != nil {
		t.Fatalf("FindByTitle() error = %v", err)
	}

	if got.Title != want.Title || got.Status != want.Status || got.Notes != want.Notes {
		t.Errorf("reloaded entry = %+v, want %+v", got, want)
	}
	if got.Progress == nil || want.Progress == nil || *got.Progress != *want.Progress {
		t.Errorf("reloaded Progress = %v, want %v", got.Progress, want.Progress)
	}
	if !slicesOfDatesEqual(got.WatchSessions, want.WatchSessions) {
		t.Errorf("reloaded WatchSessions = %v, want %v", got.WatchSessions, want.WatchSessions)
	}
	if got.Rating == nil || *got.Rating != *want.Rating {
		t.Errorf("reloaded Rating = %v, want %v", got.Rating, want.Rating)
	}

	if got.TotalRewatch() != 1 {
		t.Errorf("TotalRewatch() = %d, want 1", got.TotalRewatch())
	}
	if got.StartedAt() == nil || !got.StartedAt().Equal(day("2025-01-07")) {
		t.Errorf("StartedAt() = %v, want 2025-01-07", got.StartedAt())
	}
	if got.LastWatch() == nil || !got.LastWatch().Equal(day("2026-03-05")) {
		t.Errorf("LastWatch() = %v, want 2026-03-05", got.LastWatch())
	}
}

func slicesOfDatesEqual(a, b [][]time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if !a[i][j].Equal(b[i][j]) {
				return false
			}
		}
	}
	return true
}

func TestEntriesPreserveInsertionOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}

	titles := []string{"Zeta", "Alpha", "Mid"}
	for _, title := range titles {
		if _, err := s.Add(Anime{Title: title}); err != nil {
			t.Fatal(err)
		}
	}

	assertOrder := func(t *testing.T, s *Store) {
		t.Helper()
		got := s.Entries(nil)
		if len(got) != len(titles) {
			t.Fatalf("Entries() = %d entries, want %d", len(got), len(titles))
		}
		for i, title := range titles {
			if got[i].Title != title {
				t.Errorf("Entries()[%d] = %q, want %q", i, got[i].Title, title)
			}
		}
	}

	assertOrder(t, s)

	reloaded, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen OpenStore() error = %v", err)
	}
	assertOrder(t, reloaded)
}

func TestWriteInBackgroundFlushesOnClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	s.WriteInBackground(func(err error) { t.Errorf("background write: %v", err) })
	for i := range 50 {
		if _, err := s.Add(Anime{Title: "show " + strconv.Itoa(i)}); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reloaded, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen OpenStore() error = %v", err)
	}
	if got := len(reloaded.Entries(nil)); got != 50 {
		t.Fatalf("reloaded %d entries, want 50", got)
	}
}

func TestSaveThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real", "anime.csv")
	link := filepath.Join(dir, "link.csv")
	if err := os.Mkdir(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, nil, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}

	s, err := OpenStore(link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(Anime{Title: "X"}); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link was replaced: %v, %v", info, err)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Errorf("mode = %o, want 640", got)
	}
	reopened, err := OpenStore(target)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(reopened.Entries(nil)); n != 1 {
		t.Errorf("target has %d entries, want 1", n)
	}
}

func TestLoadHeader(t *testing.T) {
	const row = "X,1,watching,,,\n"
	columns := "title,progress,status,watch_sessions,rating,notes\n"
	for name, content := range map[string]string{
		"with header":    columns + row,
		"with BOM":       "\ufeff" + columns + row,
		"without header": row,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "anime.csv")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			s, err := OpenStore(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := s.Entries(nil); len(got) != 1 || got[0].Title != "X" {
				t.Errorf("entries = %v, want just X", got)
			}
		})
	}
}
