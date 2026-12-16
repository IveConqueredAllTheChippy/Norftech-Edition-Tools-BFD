package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xypwn/filediver/cmd/sdk-tiles/proto"
)

// The cache and the build are checked before a GL context is made, so these run without one.
func TestStartWords(t *testing.T) {
	dir := t.TempDir()
	notAFolder := filepath.Join(dir, "file")
	os.WriteFile(notAFolder, []byte("x"), 0o644)
	if _, err := openSession(dir, filepath.Join(notAFolder, "cache"), sessionOptions{}); startWord(err) != proto.ErrNoCache {
		t.Errorf("a cache folder that cannot be made gave %v", err)
	}
	foreign := filepath.Join(dir, "foreign")
	os.MkdirAll(foreign, 0o755)
	os.WriteFile(filepath.Join(foreign, "index.json"), []byte(`{"a":1}`), 0o644)
	if _, err := openSession(dir, foreign, sessionOptions{}); startWord(err) != proto.ErrNoCache {
		t.Errorf("a foreign index.json gave %v", err)
	}
	if _, err := openSession(filepath.Join(dir, "no-such-build"), filepath.Join(dir, "c"), sessionOptions{}); startWord(err) != proto.ErrNoBuild {
		t.Errorf("a missing game folder gave %v", err)
	}
}
