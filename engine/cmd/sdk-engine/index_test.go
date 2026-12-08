package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
)

func TestIndexFromSmallArchive(t *testing.T) {
	game, out := t.TempDir(), t.TempDir()
	data := filepath.Join(game, "data")
	if err := os.MkdirAll(filepath.Join(data, "game"), 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(data, "9ba626afa44a3aa3")
	var archive bytes.Buffer
	header := stingray.HeaderData{MagicNum: [4]byte{0x11, 0, 0, 0xf0}}
	if err := binary.Write(&archive, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, marker, archive.Bytes())
	first := forceSmallIndex(t, game, out)
	original, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := strings.TrimSuffix(filepath.Base(first), ".json")
	response, err := runIndex([]string{"--game", game, "--out", out, "--known-fingerprint", fingerprint})
	if err != nil || response != "unchanged" {
		t.Fatalf("warm index returned %q, %v", response, err)
	}
	writeFixture(t, marker+".patch_0", []byte("unrelated patch"))
	response, err = runIndex([]string{"--game", game, "--out", out, "--known-fingerprint", fingerprint, "--include-mods"})
	var combined struct {
		Index string
		Mods  []installedMod
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(response), &combined); err != nil {
		t.Fatal(err)
	}
	if combined.Index != "unchanged" || len(combined.Mods) != 1 ||
		combined.Mods[0].Patch != filepath.Base(marker)+".patch_0" || combined.Mods[0].Error == "" {
		t.Fatalf("expected unchanged stock index and a newly discovered damaged patch, got %s", response)
	}
	same := forceSmallIndex(t, game, out)
	actual, err := os.ReadFile(same)
	if err != nil {
		t.Fatal(err)
	}
	if first != same || !bytes.Equal(original, actual) {
		t.Fatal("adding a patch changed forced index output")
	}
	changed := time.Unix(1700000000, 0)
	if err := os.Chtimes(marker, changed, changed); err != nil {
		t.Fatal(err)
	}
	if first == forceSmallIndex(t, game, out) {
		t.Fatal("stock modification time was ignored")
	}
	response, err = runIndex([]string{"--game", game, "--out", out, "--known-fingerprint", fingerprint})
	if err != nil || response == "unchanged" {
		t.Fatalf("changed game returned %q, %v", response, err)
	}
	writeFixture(t, filepath.Join(data, "game", indexArmorTable), []byte("LDLD"))
	broken := forceSmallIndex(t, game, out)
	actual, err = os.ReadFile(broken)
	if err != nil {
		t.Fatal(err)
	}
	var index indexDocument
	if err := json.Unmarshal(actual, &index); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(index.FailedTables, indexTypeLibrary) {
		t.Fatal("truncated plaintext table was not reported")
	}
	if _, err := buildIndex(game, filepath.Join(game, "cache"), true, ""); err == nil {
		t.Fatal("cache inside the game folder was accepted")
	}
}

func TestMatchingHelmetPrefersNameThenTableOrder(t *testing.T) {
	helmets := []datalib.OrderedArmorKit{
		{ArmorSet: datalib.ArmorSet{Name: "Other", Id: stingray.ThinHash{Value: 9}}},
		{ArmorSet: datalib.ArmorSet{Name: "Tactical", Id: stingray.ThinHash{Value: 7}}},
		{ArmorSet: datalib.ArmorSet{Name: "Tactical", Id: stingray.ThinHash{Value: 3}}},
	}
	if got := matchingHelmet("Tactical", helmets); got != 7 {
		t.Errorf("first matching name: got %d, want 7", got)
	}
	if got := matchingHelmet("Unknown", helmets); got != 9 {
		t.Errorf("first helmet in table: got %d, want 9", got)
	}
	if got := matchingHelmet("Tactical", nil); got != 0 {
		t.Errorf("no helmets: got %d, want 0", got)
	}
}

func forceSmallIndex(t *testing.T, game, out string) string {
	t.Helper()
	response, err := buildIndex(game, out, true, "")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(response, "built ")
}

func writeFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestEmbeddedKitAvailability(t *testing.T) {
	archive, unit := stingray.Sum("archive"), stingray.Sum("kit/unit")
	data := &stingray.DataDir{
		Archives: map[stingray.Hash][]stingray.FileID{archive: nil},
		Files:    map[stingray.FileID][]stingray.FileInfo{stingray.NewFileID(unit, stingray.Sum("unit")): nil},
	}
	kit := datalib.OrderedArmorKit{
		ArmorSet: datalib.ArmorSet{Archive: archive},
		Pieces:   []datalib.OrderedArmorPiece{{}, {Unit: unit}},
	}
	if !indexKitAvailable(data, kit) {
		t.Fatal("available kit was dropped")
	}
	kit.Pieces = append(kit.Pieces, datalib.OrderedArmorPiece{Unit: stingray.Sum("missing")})
	if indexKitAvailable(data, kit) {
		t.Fatal("kit with a missing unit was retained")
	}
	kit.Pieces = kit.Pieces[:1]
	kit.Archive = stingray.Sum("missing archive")
	if indexKitAvailable(data, kit) {
		t.Fatal("kit with only placeholders and a missing archive was retained")
	}
}

func TestPlainTypelibDoesNotReplaceBuiltIn(t *testing.T) {
	var payload bytes.Buffer
	header := datalib.DLTypeLibHeader{ID: [4]byte{'L', 'T', 'L', 'D'}, Version: 4}
	if err := binary.Write(&payload, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	plain, err := datalib.ParseTypeLib(payload.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	embedded, err := datalib.ParseTypeLib(nil)
	if err != nil {
		t.Fatal(err)
	}
	if plain == embedded {
		t.Fatal("plain table replaced the built-in one")
	}
}
