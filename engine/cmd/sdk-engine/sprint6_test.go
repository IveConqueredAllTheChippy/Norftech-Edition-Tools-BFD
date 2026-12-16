package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qmuntal/gltf"
	"github.com/xypwn/filediver/app"
	"github.com/xypwn/filediver/stingray"
)

func TestIndexRejectsDamagedArchive(t *testing.T) {
	game := t.TempDir()
	data := filepath.Join(game, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	header := stingray.HeaderData{MagicNum: [4]byte{0x11, 0, 0, 0xf0}, NumTypes: 1}
	if err := binary.Write(&archive, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(data, "9ba626afa44a3aa3"), archive.Bytes())
	if _, err := buildIndex(game, t.TempDir(), true, ""); err == nil ||
		!strings.Contains(err.Error(), "damaged archive: contents table exceeds file size") {
		t.Fatalf("expected archive table size refusal, got %v", err)
	}
}

func TestExportRejectsUnknownArchive(t *testing.T) {
	e := &engine{app: &app.App{DataDir: &stingray.DataDir{}}}
	err := e.glb(context.Background(), t.TempDir(), "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", &manifest{}, false)
	if err == nil || !strings.Contains(err.Error(), "is absent from this build") {
		t.Fatalf("expected unknown archive refusal, got %v", err)
	}
}

func TestStockArchiveNames(t *testing.T) {
	for name, want := range map[string]bool{
		"9ba626afa44a3aa3": true, "9ba626afa44a3aa3.stream": true, "bundles.1.nxa": true,
		"9ba626afa44a3aa3.patch_0": false, "9ba626afa44a3aa3.old": false, "bundles.old.nxa": false,
	} {
		if isStockArchive(name) != want {
			t.Errorf("wrong stock archive classification for %q", name)
		}
	}
}

func TestPruneKeepsCurrentAndFourNewest(t *testing.T) {
	out := t.TempDir()
	for i := range 8 {
		path := filepath.Join(out, fmt.Sprintf("%064x.json", i))
		writeFixture(t, path, nil)
		stamp := time.Unix(int64(i), 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(t, filepath.Join(out, "notes.json"), nil)
	if err := pruneIndexes(out, filepath.Join(out, fmt.Sprintf("%064x.json", 0))); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"0000.json", "0004.json", "0005.json", "0006.json", "0007.json", "notes.json"}
	if len(entries) != len(want) {
		t.Fatalf("remaining cache entries: %v", entries)
	}
	for i, entry := range entries {
		if !strings.HasSuffix(entry.Name(), want[i]) {
			t.Errorf("unexpected cache entry %q", entry.Name())
		}
	}
}

func TestExportRejectsStagingInGameAndStaleFingerprint(t *testing.T) {
	game, out := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(game, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		out, message string
	}{
		{game, "staging must be outside the game folder"},
		{out, "The game files have changed. Search again."},
	} {
		args := []string{"--game", game, "--out", check.out, "--fingerprint", strings.Repeat("0", 64)}
		_, err := new(engine).run(context.Background(), "export-glb", args, &requestStage{})
		if err == nil || err.Error() != check.message {
			t.Errorf("got %v, want %q", err, check.message)
		}
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Fatalf("failed export left staging: %v, %v", entries, err)
	}
}

func TestServeExitsOnClosedInput(t *testing.T) {
	idle := 2 * time.Second
	done := make(chan error, 1)
	go func() {
		done <- serve(strings.NewReader(""), &bytes.Buffer{}, idle)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(idle / 2):
		t.Fatal("serve did not exit on EOF")
	}
}

func TestVertexColoursBecomeCustomAttributes(t *testing.T) {
	attributes := map[string]uint32{"POSITION": 0, "COLOR_0": 1, "COLOR_1": 2}
	doc := &gltf.Document{Meshes: []*gltf.Mesh{{Primitives: []*gltf.Primitive{{Attributes: attributes}}}}}
	preserveVertexColours(doc)
	want := map[string]uint32{"POSITION": 0, "_COLOR_0": 1, "_COLOR_1": 2}
	if !maps.Equal(attributes, want) {
		t.Fatalf("got %v, want %v", attributes, want)
	}
}
