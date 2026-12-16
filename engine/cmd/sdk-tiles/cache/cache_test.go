package cache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var reads = []Read{{"0000000000000001", "00000000000000aa", 0, "s1"}, {"0000000000000002", "00000000000000bb", 1, "s2"}}

func TestKeyChangesWithAnyInput(t *testing.T) {
	base := Key("h1", 140, reads)
	rev := []Read{reads[1], reads[0]}
	if Key("h1", 140, rev) != base {
		t.Error("the order the files were read in changed the key")
	}
	changed := []Read{reads[0], {"0000000000000002", "00000000000000bb", 1, "s2x"}}
	absent := []Read{reads[0], {"0000000000000002", "00000000000000bb", 1, ""}}
	fewer := reads[:1]
	for name, k := range map[string]string{
		"helper": Key("h2", 140, reads), "size": Key("h1", 141, reads),
		"bytes": Key("h1", 140, changed), "absent": Key("h1", 140, absent), "fewer": Key("h1", 140, fewer),
	} {
		if k == base {
			t.Errorf("%s did not change the key", name)
		}
	}
}

func TestSaveOpenAndValid(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, "h1")
	if err != nil {
		t.Fatal(err)
	}
	const hash = "00000000000000ff"
	os.WriteFile(s.TilePath(hash), []byte("png"), 0o644)
	s.Units[hash] = Entry{Key: Key("h1", 140, reads), Slow: true}
	s.Reads[hash] = reads
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index.json")); strings.Contains(string(b), dir) {
		t.Error("index.json holds the cache folder path")
	}
	s2, err := Open(dir, "h1")
	if err != nil || len(s2.Units) != 1 {
		t.Fatalf("%v %d", err, len(s2.Units))
	}
	same := func(r Read) string { return r.Sum }
	if !s2.Valid(hash, 140, same) {
		t.Error("an untouched entry is not valid")
	}
	if s2.Valid(hash, 141, same) {
		t.Error("another size is valid")
	}
	if s2.Valid(hash, 140, func(r Read) string { return r.Sum + "x" }) {
		t.Error("a changed file is still valid")
	}
	os.Remove(s2.TilePath(hash))
	if s2.Valid(hash, 140, same) {
		t.Error("an entry whose picture is gone is valid")
	}
	if s3, _ := Open(dir, "h2"); len(s3.Units) != 0 {
		t.Error("another helper version kept the old entries")
	}
}

func TestReset(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, "h1")
	os.WriteFile(s.TilePath("00000000000000ff"), []byte("png"), 0o644)
	s.Units["00000000000000ff"] = Entry{}
	s.Save()
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(filepath.Join(dir, "tiles"))
	if len(s.Units) != 0 || len(left) != 0 {
		t.Fatal("redraw everything left something")
	}
	if _, err := os.Stat(filepath.Join(dir, "index.json")); err == nil {
		t.Fatal("index.json is still there")
	}
}

// A folder that has no index is new; opening it, resetting it, or opening it with another helper version must leave
// files that are not this cache's pictures alone.
func TestForeignFilesSurvive(t *testing.T) {
	dir := t.TempDir()
	tiles := filepath.Join(dir, "tiles")
	os.MkdirAll(filepath.Join(tiles, "sub"), 0o755)
	os.WriteFile(filepath.Join(tiles, "keep.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(tiles, "sub", "deep.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(tiles, "00000000000000ff.png"), []byte("png"), 0o644)
	check := func(step string) {
		t.Helper()
		for _, p := range []string{"keep.txt", "sub/deep.txt"} {
			if _, err := os.Stat(filepath.Join(tiles, p)); err != nil {
				t.Fatalf("%s removed %s", step, p)
			}
		}
	}
	s, err := Open(dir, "h1")
	if err != nil {
		t.Fatal(err)
	}
	check("open without an index")
	if _, err := os.Stat(filepath.Join(tiles, "00000000000000ff.png")); err != nil {
		t.Fatal("a picture of a folder with no index was removed")
	}
	s.Units["00000000000000ff"] = Entry{}
	s.Save()
	if _, err := Open(dir, "h2"); err != nil {
		t.Fatal(err)
	}
	check("open with another helper version")
	if _, err := os.Stat(filepath.Join(tiles, "00000000000000ff.png")); err == nil {
		t.Fatal("a picture of another helper version was kept")
	}
	s.Reset()
	check("reset")
}

// A folder's own index.json (no helper field), or a reads.json with no index, is refused and left as it was.
func TestForeignIndexIsRefused(t *testing.T) {
	dir := t.TempDir()
	own := []byte(`{"my":"data"}`)
	os.WriteFile(filepath.Join(dir, "index.json"), own, 0o644)
	if _, err := Open(dir, "h1"); err == nil {
		t.Fatal("a foreign index.json was accepted")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index.json")); string(b) != string(own) {
		t.Fatal("the foreign index.json was changed")
	}
	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "reads.json"), own, 0o644)
	if _, err := Open(dir, "h1"); err == nil {
		t.Fatal("a foreign reads.json was accepted")
	}
}
