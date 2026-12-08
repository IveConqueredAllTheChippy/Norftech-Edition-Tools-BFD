package exec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLookPathRequiresAbsolutePath(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(binary))
	if _, ok := LookPath(filepath.Base(binary)); ok {
		t.Fatal("accepted a bare executable name")
	}
	if _, ok := LookPath(binary); !ok {
		t.Fatal("rejected an absolute executable path")
	}
}

func TestLookPathRejectsMissingAbsoluteExecutable(t *testing.T) {
	if _, ok := LookPath(filepath.Join(t.TempDir(), "missing")); ok {
		t.Fatal("accepted an absolute path without an executable")
	}
}
