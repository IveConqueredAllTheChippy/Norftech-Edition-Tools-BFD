package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xypwn/filediver/stingray"
)

func TestLookArchiveIsTheFirstInSortedOrder(t *testing.T) {
	copies := []stingray.FileInfo{{ArchiveID: stingray.Hash{Value: 0x9000000000000000}}, {ArchiveID: stingray.Hash{Value: 0x0200000000000001}}, {ArchiveID: stingray.Hash{Value: 0x0200000000000001}}}
	got, ok := stingray.FirstArchive(copies)
	if !ok || got.Value != 0x0200000000000001 {
		t.Errorf("got %v %v, want the lowest archive hash", got, ok)
	}
	if _, ok := stingray.FirstArchive(nil); ok {
		t.Error("a unit in no archive has no look archive")
	}
	// the catalogue lists archives as 16 hex digits, sorted as text: that order must be the numbers' order
	if "0200000000000001" > "9000000000000000" {
		t.Error("hex digits must sort as numbers do")
	}
}

func TestPlainTableAcceptsOnlyAClearTable(t *testing.T) {
	dir := t.TempDir()
	clear, sealed := filepath.Join(dir, "clear"), filepath.Join(dir, "sealed")
	os.WriteFile(clear, []byte("LTLD....rest"), 0o644)
	os.WriteFile(sealed, []byte("\x00\x01 sealed bytes"), 0o644)
	if plainTable(clear) == nil || plainTable(sealed) != nil || plainTable(filepath.Join(dir, "missing")) != nil {
		t.Error("only the clear table is read; a sealed or missing one is left to the embedded table")
	}
}
