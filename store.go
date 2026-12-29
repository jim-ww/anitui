package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrTitleNotFound      = errors.New("title not found")
	ErrTitleAlreadyExists = errors.New("title already exists")
	ErrEmptyTitle         = errors.New("title cannot be empty")
)

var header = []string{"title", "progress", "status", "watch_sessions", "rating", "notes"}

const dateLayout = "2006-01-02"

// sessionSep separates watch-throughs; dateSep separates the dates within
// one watch-through. Neither collides with the date format (digits and '-'
// only) or the CSV field delimiter, so the watch_sessions cell never needs
// quoting just because of this data.
const (
	sessionSep = "|"
	dateSep    = ";"
)

// Store holds anime entries loaded from and saved to a CSV file at path.
// Entries preserve file/insertion order (Add appends, Delete/Update never
// reorder), so the file order is always "the order you added things in".
type Store struct {
	path         string
	defaultEntry Anime
	entries      []Anime

	// undo holds the entries snapshot from immediately before the last
	// mutation, so a single Undo can revert it. nil means nothing to undo.
	undo []Anime

	// w, if set, writes saves in the background (see WriteInBackground).
	w *writer
}

// Option configures defaults applied to newly Add-ed entries.
type Option func(*Store)

func WithDefaultStatus(s Status) Option {
	return func(st *Store) { st.defaultEntry.Status = s }
}

func WithDefaultProgress(p int) Option {
	return func(st *Store) { st.defaultEntry.Progress = &p }
}

// OpenStore loads entries from path, creating no file until the first save.
func OpenStore(path string, opts ...Option) (*Store, error) {
	s := &Store{
		path:         path,
		defaultEntry: Anime{Status: StatusPlanToWatch},
	}
	for _, opt := range opts {
		opt(s)
	}
	if err := s.load(); err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	return s, nil
}

// Entries returns a copy of all entries in file order, optionally filtered
// by status.
func (s *Store) Entries(status *Status) []Anime {
	entries := slices.Clone(s.entries)
	if status == nil {
		return entries
	}
	return slices.DeleteFunc(entries, func(a Anime) bool {
		return a.Status != *status
	})
}

// Add appends a new entry at the end, preserving insertion order. Fields
// left unset in a follow the store's configured defaults (see WithDefault*
// options) — callers only need to set Title, or any fields they want to
// override.
func (s *Store) Add(a Anime) (Anime, error) {
	if a.Title == "" {
		return Anime{}, ErrEmptyTitle
	}
	if _, _, found := s.findByTitle(a.Title); found {
		return Anime{}, ErrTitleAlreadyExists
	}
	s.snapshotForUndo()
	s.entries = append(s.entries, a)
	return a, s.save()
}

// DefaultEntry returns a blank entry seeded with the store's configured
// defaults, for callers building a new entry (e.g. the add form).
func (s *Store) DefaultEntry() Anime {
	return s.defaultEntry
}

func (s *Store) FindByTitle(title string) (Anime, error) {
	a, _, found := s.findByTitle(title)
	if !found {
		return Anime{}, ErrTitleNotFound
	}
	return a, nil
}

// Update replaces the entry found by originalTitle in place, preserving its
// position in file order.
func (s *Store) Update(originalTitle string, updated Anime) (Anime, error) {
	if updated.Title == "" {
		return Anime{}, ErrEmptyTitle
	}
	_, i, found := s.findByTitle(originalTitle)
	if !found {
		return Anime{}, ErrTitleNotFound
	}
	if _, j, found := s.findByTitle(updated.Title); found && j != i {
		return Anime{}, ErrTitleAlreadyExists
	}
	s.snapshotForUndo()
	s.entries[i] = updated
	return updated, s.save()
}

func (s *Store) Delete(title string) error {
	_, i, found := s.findByTitle(title)
	if !found {
		return ErrTitleNotFound
	}
	s.snapshotForUndo()
	s.entries = slices.Delete(s.entries, i, i+1)
	return s.save()
}

func (s *Store) snapshotForUndo() {
	s.undo = slices.Clone(s.entries)
}

// Undo reverts the last Add, Update, or Delete, restoring entries to how
// they were immediately before it and saving. Only one level of undo is
// kept; a second call with nothing left to undo is a no-op.
func (s *Store) Undo() (bool, error) {
	if s.undo == nil {
		return false, nil
	}
	s.entries = s.undo
	s.undo = nil
	return true, s.save()
}

func (s *Store) findByTitle(title string) (a Anime, idx int, found bool) {
	i := slices.IndexFunc(s.entries, func(a Anime) bool {
		return strings.EqualFold(strings.TrimSpace(a.Title), strings.TrimSpace(title))
	})
	if i == -1 {
		return Anime{}, -1, false
	}
	return s.entries[i], i, true
}

func (s *Store) load() error {
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return fmt.Errorf("parse csv: %w", err)
	}
	if len(records) == 0 {
		return nil
	}
	if isHeader(records[0]) {
		records = records[1:]
	}

	entries := make([]Anime, 0, len(records))
	for _, record := range records {
		a, err := parseRecord(record)
		if err != nil {
			return fmt.Errorf("invalid entry %v: %w", record, err)
		}
		entries = append(entries, a)
	}
	s.entries = entries
	return nil
}

// isHeader reports whether record is the header row rather than an entry, so
// that a file without one doesn't lose its first entry.
func isHeader(record []string) bool {
	if len(record) != len(header) {
		return false
	}
	title := strings.TrimPrefix(record[0], "\ufeff") // added by some spreadsheet apps
	return strings.EqualFold(strings.TrimSpace(title), header[0]) &&
		strings.EqualFold(strings.TrimSpace(record[2]), header[2])
}

func parseRecord(record []string) (Anime, error) {
	if len(record) != len(header) {
		return Anime{}, fmt.Errorf("want %d fields, have %d", len(header), len(record))
	}

	var progress *int
	if record[1] != "" {
		p, err := strconv.Atoi(record[1])
		if err != nil {
			return Anime{}, fmt.Errorf("progress: %w", err)
		}
		progress = ptr(p)
	}
	status, valid := ParseStatus(record[2])
	if !valid {
		return Anime{}, fmt.Errorf("status: invalid value %q", record[2])
	}
	sessions, err := parseSessions(record[3])
	if err != nil {
		return Anime{}, fmt.Errorf("watch_sessions: %w", err)
	}
	var rating *float32
	if record[4] != "" {
		r, err := strconv.ParseFloat(record[4], 32)
		if err != nil {
			return Anime{}, fmt.Errorf("rating: %w", err)
		}
		rating = ptr(float32(r))
	}

	return Anime{
		Title:         record[0],
		Progress:      progress,
		Status:        status,
		WatchSessions: sessions,
		Rating:        rating,
		Notes:         record[5],
	}, nil
}

// parseSessions parses a watch_sessions cell like "2025-01-07;2025-01-08|2026-03-01"
// into one date slice per watch-through.
func parseSessions(s string) ([][]time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	sessionParts := strings.Split(s, sessionSep)
	sessions := make([][]time.Time, len(sessionParts))
	for i, part := range sessionParts {
		if part == "" {
			continue
		}
		dateParts := strings.Split(part, dateSep)
		dates := make([]time.Time, len(dateParts))
		for j, ds := range dateParts {
			ds = strings.TrimSpace(ds)
			t, err := time.Parse(dateLayout, ds)
			if err != nil {
				return nil, fmt.Errorf("invalid date %q (want YYYY-MM-DD)", ds)
			}
			dates[j] = t
		}
		sessions[i] = dates
	}
	return sessions, nil
}

// save writes entries out without ever leaving the CSV file in a corrupted
// or truncated state. It writes the full new content to a temp file in the
// same directory, fsyncs it, backs up the existing file to path+".bak", and
// only then atomically renames the temp file into place. A crash or disk
// error at any point before the final rename leaves the original file (and
// its .bak) untouched.
// save persists entries: right away, or via the background writer if one
// is running.
func (s *Store) save() error {
	if s.w != nil {
		s.w.submit(slices.Clone(s.entries))
		return nil
	}
	return writeEntries(s.path, s.entries)
}

// WriteInBackground makes saves return immediately, with the file written
// by a background goroutine; onErr is called (from that goroutine) if a
// write fails. Saves queued while a write is in progress are coalesced into
// one write of the latest entries. Close must be called to flush.
func (s *Store) WriteInBackground(onErr func(error)) {
	s.w = newWriter(s.path, onErr)
}

// Close waits for any pending background write and stops the writer,
// returning the last write error, if any.
func (s *Store) Close() error {
	if s.w == nil {
		return nil
	}
	err := s.w.close()
	s.w = nil
	return err
}

// writer serializes background writes of entry snapshots to path.
type writer struct {
	path  string
	onErr func(error)

	mu      sync.Mutex
	pending []Anime
	queued  bool
	lastErr error

	wake chan struct{}
	done chan struct{}
}

func newWriter(path string, onErr func(error)) *writer {
	w := &writer{path: path, onErr: onErr, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go w.loop()
	return w
}

func (w *writer) submit(entries []Anime) {
	w.mu.Lock()
	w.pending, w.queued = entries, true
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *writer) loop() {
	defer close(w.done)
	for range w.wake {
		w.flush()
	}
	w.flush() // anything submitted right before close
}

// flush writes the pending snapshot, if any.
func (w *writer) flush() {
	w.mu.Lock()
	entries, queued := w.pending, w.queued
	w.pending, w.queued = nil, false
	w.mu.Unlock()
	if !queued {
		return
	}
	err := writeEntries(w.path, entries)
	w.mu.Lock()
	w.lastErr = err
	w.mu.Unlock()
	if err != nil && w.onErr != nil {
		w.onErr(err)
	}
}

func (w *writer) close() error {
	close(w.wake)
	<-w.done
	return w.lastErr
}

// resolveTarget returns the file that path refers to, following symlinks,
// and its permissions. A path that doesn't exist yet is returned as is, with
// mode 0.
func resolveTarget(path string) (target string, mode os.FileMode, err error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return path, 0, nil
	}
	target, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", 0, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", 0, err
	}
	return target, info.Mode().Perm(), nil
}

// writeEntries atomically replaces the file at path with entries, keeping
// the previous version as a backup. If path is a symlink, the file it points
// to is replaced, not the link.
func writeEntries(path string, entries []Anime) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	target, mode, err := resolveTarget(path)
	if err != nil {
		return fmt.Errorf("resolve path: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // no-op once the rename below succeeds

	w := csv.NewWriter(tmp)
	if err := w.Write(header); err != nil {
		tmp.Close()
		return fmt.Errorf("write header: %w", err)
	}
	for _, a := range entries {
		if err := w.Write(toRecord(a)); err != nil {
			tmp.Close()
			return fmt.Errorf("write entry %q: %w", a.Title, err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		tmp.Close()
		return fmt.Errorf("flush: %w", err)
	}
	if mode != 0 {
		if err := tmp.Chmod(mode); err != nil {
			tmp.Close()
			return fmt.Errorf("set permissions: %w", err)
		}
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := backupFile(path); err != nil {
		return fmt.Errorf("backup: %w", err)
	}

	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("replace file: %w", err)
	}
	return nil
}

// backupFile copies path to path+".bak", leaving path itself untouched. A
// missing path (nothing saved yet) is not an error.
func backupFile(path string) error {
	src, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(path + ".bak")
	if err != nil {
		return err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	return dst.Sync()
}

func toRecord(a Anime) []string {
	return []string{
		a.Title,
		formatProgress(a.Progress),
		a.Status.String(),
		formatSessions(a.WatchSessions),
		formatRating(a.Rating),
		a.Notes,
	}
}

func formatSessions(sessions [][]time.Time) string {
	parts := make([]string, len(sessions))
	for i, session := range sessions {
		dateStrs := make([]string, len(session))
		for j, t := range session {
			dateStrs[j] = t.Format(dateLayout)
		}
		parts[i] = strings.Join(dateStrs, dateSep)
	}
	return strings.Join(parts, sessionSep)
}

func formatProgress(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func formatRating(r *float32) string {
	if r == nil {
		return ""
	}
	return strconv.FormatFloat(float64(*r), 'f', -1, 32)
}

func ptr[T any](v T) *T { return &v }
