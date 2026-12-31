package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

// lockTimeout is how long a write waits for other instances to finish theirs.
const lockTimeout = 10 * time.Second

// dataFile is the CSV file at path, possibly shared with other instances.
type dataFile struct {
	path string
	// base is the entries last read from or written to the file; what
	// differs from them is what we changed ourselves.
	base []Anime
	// seen identifies the version of the file last read by refresh.
	seen os.FileInfo
}

// refresh returns mine updated with what changed in the file since it was
// last read or written. A missing file changes nothing.
func (f *dataFile) refresh(mine []Anime) ([]Anime, error) {
	info, err := os.Stat(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return mine, nil
	}
	if err != nil {
		return nil, err
	}
	if f.seen != nil && os.SameFile(f.seen, info) && f.seen.ModTime().Equal(info.ModTime()) && f.seen.Size() == info.Size() {
		return mine, nil
	}
	f.seen = info
	disk, err := readEntries(f.path)
	if err != nil {
		return nil, err
	}
	merged := mergeEntries(f.base, mine, disk)
	f.base = disk
	return merged, nil
}

// write saves mine, keeping what other instances wrote in the meantime. The
// file is locked throughout, so only one instance writes at a time.
func (f *dataFile) write(mine []Anime) error {
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	unlock, err := lockFile(f.path)
	if err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	defer unlock()

	disk, err := readEntries(f.path)
	if errors.Is(err, os.ErrNotExist) {
		disk = f.base
	} else if err != nil {
		return err
	}
	if err := writeEntries(f.path, mergeEntries(f.base, mine, disk)); err != nil {
		return err
	}
	f.base = mine
	return nil
}

// lockFile waits for exclusive write access to path among anitui instances.
// The lock is a sibling ".lock" file, since path itself is replaced on every
// write.
func lockFile(path string) (unlock func() error, err error) {
	target, _, err := resolveTarget(path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	defer cancel()
	fl := flock.New(target + ".lock")
	if _, err := fl.TryLockContext(ctx, 10*time.Millisecond); err != nil {
		return nil, err
	}
	return fl.Unlock, nil
}

// mergeEntries applies the changes made between base and mine to disk.
// Entries are matched by title. One changed on both sides ends up as in mine.
func mergeEntries(base, mine, disk []Anime) []Anime {
	if equalEntries(base, disk) {
		return mine
	}
	if equalEntries(base, mine) {
		return disk
	}
	_, baseByKey := keyEntries(base)
	mineKeys, mineByKey := keyEntries(mine)
	diskKeys, diskByKey := keyEntries(disk)

	// changed reports whether mine added or edited the entry for key.
	changed := func(key string) bool {
		a, inMine := mineByKey[key]
		b, inBase := baseByKey[key]
		return inMine && !(inBase && equalEntry(a, b))
	}

	merged := make([]Anime, 0, len(disk)+1)
	for _, key := range diskKeys {
		_, inBase := baseByKey[key]
		_, inMine := mineByKey[key]
		switch {
		case changed(key):
			merged = append(merged, mineByKey[key])
		case inBase && !inMine: // deleted
		default:
			merged = append(merged, diskByKey[key])
		}
	}
	for _, key := range mineKeys {
		if _, inDisk := diskByKey[key]; !inDisk && changed(key) {
			merged = append(merged, mineByKey[key])
		}
	}
	return merged
}

// keyEntries indexes entries by title, also returning the keys in order.
// Repeated titles, possible in a hand-edited file, are numbered to keep them
// apart.
func keyEntries(entries []Anime) (keys []string, byKey map[string]Anime) {
	byKey = make(map[string]Anime, len(entries))
	count := make(map[string]int, len(entries))
	for _, a := range entries {
		title := strings.ToLower(strings.TrimSpace(a.Title))
		key := title + "\x00" + strconv.Itoa(count[title])
		count[title]++
		keys = append(keys, key)
		byKey[key] = a
	}
	return keys, byKey
}

func equalEntries(a, b []Anime) bool {
	return slices.EqualFunc(a, b, equalEntry)
}

// equalEntry reports whether a and b are saved identically.
func equalEntry(a, b Anime) bool {
	return slices.Equal(toRecord(a), toRecord(b))
}
