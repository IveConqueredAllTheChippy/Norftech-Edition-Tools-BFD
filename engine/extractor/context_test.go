package extractor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOutputPathContainment(t *testing.T) {
	output := t.TempDir()
	outside := t.TempDir()
	ctx := &Context{outDir: output, outPath: "models/unit"}
	writer, err := ctx.CreateFile(".glb")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(output, "models", "unit.glb")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(output, "external")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../unit", "external/unit"} {
		ctx.outPath = name
		if f, err := ctx.CreateFile(".glb"); err == nil {
			f.Close()
			t.Fatalf("CreateFile accepted %q", name)
		}
		if _, err := ctx.AllocateFile(".glb"); err == nil {
			t.Fatalf("AllocateFile accepted %q", name)
		}
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("outside folder changed: %v, %v", entries, err)
	}
}
