package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
)

func openTestStore(t *testing.T, path string) *Store {
	t.Helper()
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func assertTitles(t *testing.T, s *Store, want ...string) {
	t.Helper()
	var got []string
	for _, a := range s.Entries(nil) {
		got = append(got, a.Title)
	}
	if !slices.Equal(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func add(t *testing.T, s *Store, titles ...string) {
	t.Helper()
	for _, title := range titles {
		_, err := s.Add(Anime{Title: title})
		must(t, err)
	}
}

func refresh(t *testing.T, s *Store) {
	t.Helper()
	_, err := s.Refresh()
	must(t, err)
}

func TestInstancesKeepEachOthersChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	a := openTestStore(t, path)
	add(t, a, "one", "two", "three")
	b := openTestStore(t, path)

	_, err := a.Update("one", Anime{Title: "one", Progress: ptr(5)})
	must(t, err)
	must(t, b.Delete("two"))
	add(t, b, "four")
	add(t, a, "five")

	refresh(t, a)
	refresh(t, b)
	for _, s := range []*Store{a, b, openTestStore(t, path)} {
		assertTitles(t, s, "one", "three", "four", "five")
		if one, err := s.FindByTitle("one"); err != nil || one.Progress == nil || *one.Progress != 5 {
			t.Errorf("one = %+v, %v, want progress 5", one, err)
		}
	}
}

func TestUndoKeepsOtherInstancesChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	a := openTestStore(t, path)
	add(t, a, "one", "two")
	b := openTestStore(t, path)

	must(t, a.Delete("one"))
	add(t, b, "three")
	refresh(t, a)
	assertTitles(t, a, "two", "three")
	_, err := a.Undo()
	must(t, err)
	assertTitles(t, openTestStore(t, path), "two", "three", "one")
}

func TestConcurrentInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	const instances, adds = 5, 10
	var wg sync.WaitGroup
	for i := range instances {
		wg.Go(func() {
			s, err := OpenStore(path)
			if err != nil {
				t.Error(err)
				return
			}
			s.WriteInBackground(func(err error) { t.Error(err) })
			for j := range adds {
				if _, err := s.Add(Anime{Title: strconv.Itoa(i) + "-" + strconv.Itoa(j)}); err != nil {
					t.Error(err)
				}
				if _, err := s.Refresh(); err != nil {
					t.Error(err)
				}
			}
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := len(openTestStore(t, path).Entries(nil)); n != instances*adds {
		t.Errorf("%d entries, want %d", n, instances*adds)
	}
}

func TestSaveAfterFileRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	s := openTestStore(t, path)
	add(t, s, "one")
	must(t, os.Remove(path))
	refresh(t, s)
	add(t, s, "two")
	assertTitles(t, openTestStore(t, path), "one", "two")
}

func TestSaveKeepsUnreadableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anime.csv")
	s := openTestStore(t, path)
	add(t, s, "one")
	must(t, os.WriteFile(path, []byte("broken\n"), 0o644))
	if _, err := s.Add(Anime{Title: "two"}); err == nil {
		t.Error("Add() over an unreadable file should fail")
	}
	if got, _ := os.ReadFile(path); string(got) != "broken\n" {
		t.Errorf("file = %q, want it untouched", got)
	}

	must(t, os.WriteFile(path, []byte("one,,watching,,,\nother,,watching,,,\n"), 0o644))
	refresh(t, s)
	assertTitles(t, s, "one", "other", "two")
}
