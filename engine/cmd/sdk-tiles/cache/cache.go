// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2, slice C: the per-build tile cache).

// Package cache is the tile cache of one build: <dir>/tiles/<hash>.png, <dir>/index.json (per unit
// {key, error, ms_load, ms_draw, peak_mb, slow, drawn_at} and the helper's version) and <dir>/reads.json
// (the files each tile read, so a key can be worked out again without drawing).
//
// The key of a tile is a hash over every file the tile read, as it opened them, plus the helper's version and the
// tile size. index.json holds no folder path.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var tileName = regexp.MustCompile(`^[0-9a-f]{16}\.png$`)

// ErrForeign is returned for a folder that holds an index.json or reads.json this cache did not write. Saving would
// overwrite it, so the folder is refused.
var ErrForeign = errors.New("the cache folder holds an index.json or reads.json that is not this cache's")

// Read is one file (or one part of it) a tile read. Sum is the SHA-256 of its bytes, empty if it does not exist.
type Read struct {
	Name string `json:"n"` // file name hash, 16 hex digits
	Type string `json:"t"` // file type hash, 16 hex digits
	Data int    `json:"d"` // 0 main, 1 stream, 2 gpu
	Sum  string `json:"s"`
}

// Entry is the index record of one unit.
type Entry struct {
	Key     string `json:"key"`
	Error   string `json:"error"` // empty when the tile was drawn
	MsLoad  int64  `json:"ms_load"`
	MsDraw  int64  `json:"ms_draw"`
	PeakMB  int    `json:"peak_mb"`
	Slow    bool   `json:"slow"`
	DrawnAt string `json:"drawn_at"` // RFC 3339, UTC
	// Meshes drawn (labels) and whether they differ from the meshes the import shows.
	Meshes  []string `json:"meshes,omitempty"`
	Partial bool     `json:"partial,omitempty"`
	Tris    uint64   `json:"tris,omitempty"`
}

type index struct {
	Helper string           `json:"helper"`
	Units  map[string]Entry `json:"units"`
}

// Store is one build's cache folder.
type Store struct {
	Dir    string
	Helper string
	Units  map[string]Entry
	Reads  map[string][]Read
}

// Key works out the key of a tile from the reads (their Sum fields must be filled).
func Key(helper string, size int, reads []Read) string {
	rs := slices.Clone(reads)
	slices.SortFunc(rs, func(a, b Read) int {
		return strings.Compare(fmt.Sprintf("%s/%s/%d", a.Name, a.Type, a.Data), fmt.Sprintf("%s/%s/%d", b.Name, b.Type, b.Data))
	})
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%d\n", helper, size)
	for _, r := range rs {
		fmt.Fprintf(h, "%s %s %d %s\n", r.Name, r.Type, r.Data, r.Sum)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Open opens the cache folder, creating it if it is new. A cache written by another helper version is emptied: its
// keys could not match anyway.
func Open(dir, helper string) (*Store, error) {
	s, err := OpenRead(dir)
	if err != nil {
		return nil, err
	}
	s.Dir = dir
	// Only an index that names another helper version empties the cache; a folder with no index is taken as new.
	if s.Helper != "" && s.Helper != helper {
		if err := s.Reset(); err != nil {
			return nil, err
		}
	}
	s.Helper = helper
	return s, os.MkdirAll(filepath.Join(dir, "tiles"), 0o755)
}

// OpenRead loads a cache folder without creating or changing anything. A folder with no index gives an empty store.
func OpenRead(dir string) (*Store, error) {
	s := &Store{Dir: dir, Units: map[string]Entry{}, Reads: map[string][]Read{}}
	b, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(dir, "reads.json")); err == nil {
			return nil, ErrForeign
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var ix index
	if err := json.Unmarshal(b, &ix); err != nil {
		return nil, fmt.Errorf("index.json: %w", err)
	}
	if ix.Helper == "" {
		return nil, ErrForeign // an index.json this cache did not write
	}
	s.Helper = ix.Helper
	if ix.Units != nil {
		s.Units = ix.Units
	}
	if b, err := os.ReadFile(filepath.Join(dir, "reads.json")); err == nil {
		if err := json.Unmarshal(b, &s.Reads); err != nil {
			return nil, fmt.Errorf("reads.json: %w", err)
		}
	}
	return s, nil
}

// Save writes index.json and reads.json (each through a temporary file, so a stop in the middle leaves the old one).
func (s *Store) Save() error {
	b, err := json.MarshalIndent(index{Helper: s.Helper, Units: s.Units}, "", " ")
	if err != nil {
		return err
	}
	r, err := json.Marshal(s.Reads)
	if err != nil {
		return err
	}
	// reads first: an index entry never points at reads that are not on disk
	if err := writeAtomic(filepath.Join(s.Dir, "reads.json"), r); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.Dir, "index.json"), b)
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Reset empties the cache ("Redraw everything").
func (s *Store) Reset() error {
	s.Units, s.Reads = map[string]Entry{}, map[string][]Read{}
	for _, name := range []string{"index.json", "reads.json"} {
		if err := os.Remove(filepath.Join(s.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	// Only the pictures this cache writes (<16 hex digits>.png) are removed; anything else in the folder stays.
	dir := filepath.Join(s.Dir, "tiles")
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, f := range files {
		if !f.IsDir() && tileName.MatchString(f.Name()) {
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil {
				return err
			}
		}
	}
	return os.MkdirAll(dir, 0o755)
}

// TilePath is where the picture of a unit is. The hash must already be checked (16 lowercase hex digits).
func (s *Store) TilePath(hash string) string { return filepath.Join(s.Dir, "tiles", hash+".png") }

// Valid reports whether the entry of a unit still holds for the build the sum function reads: every file the
// tile read has the same bytes, and a drawn tile's picture is there. sum gives the SHA-256 of a part of a file, or
// "" if it does not exist.
func (s *Store) Valid(hash string, size int, sum func(Read) string) bool {
	e, ok := s.Units[hash]
	if !ok {
		return false
	}
	reads := slices.Clone(s.Reads[hash])
	if len(reads) == 0 {
		return false
	}
	for i := range reads {
		reads[i].Sum = sum(reads[i])
	}
	if Key(s.Helper, size, reads) != e.Key {
		return false
	}
	if e.Error == "" {
		if _, err := os.Stat(s.TilePath(hash)); err != nil {
			return false
		}
	}
	return true
}

// CopyTile copies the picture of a unit from another cache into this one.
func (s *Store) CopyTile(from *Store, hash string) error {
	in, err := os.Open(from.TilePath(hash))
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(s.TilePath(hash))
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
