package app

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
	"golang.org/x/crypto/nacl/box"
)

func TestSealedCustomizationTables(t *testing.T) {
	game := t.TempDir()
	tables := filepath.Join(game, "data", "game")
	if err := os.MkdirAll(tables, 0700); err != nil {
		t.Fatal(err)
	}
	public, private, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	typelib := make([]byte, 116)
	copy(typelib, "LTLD")
	binary.LittleEndian.PutUint32(typelib[8:], 2)
	binary.LittleEndian.PutUint32(typelib[36:], uint32(datalib.Sum("HelldiverCustomizationPieceInfo")))
	binary.LittleEndian.PutUint32(typelib[40:], uint32(datalib.Sum("HelldiverCustomizationPassiveBonusSettings")))
	binary.LittleEndian.PutUint32(typelib[56:], 72)
	binary.LittleEndian.PutUint32(typelib[92:], 32)
	for name, data := range map[string][]byte{
		"dl_library.dl_typelib":                          typelib,
		"generated_customization_armor_sets.dl_bin":      make([]byte, 4),
		"generated_customization_passive_bonuses.dl_bin": make([]byte, 4),
	} {
		sealed, err := box.SealAnonymous(nil, data, public, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tables, name), sealed, 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name, body, want string
		withKey          bool
		warnFallback     bool
		tableOverride    []byte
	}{
		{"right", fmt.Sprintf("PK = '%x'\nSK = '%x'\n", public[:], private[:]), "build", true, false, nil},
		{"wrong", fmt.Sprintf("PK = '%064d'\nSK = '%064d'\n", 1, 2), "embedded", true, true, nil},
		{"damaged", "not a key file", "embedded", true, true, nil},
		{"missing", "", "embedded", true, true, nil},
		{"no key requested", "", "embedded", false, false, nil},
		{"empty table", "", "embedded", false, false, []byte{}},
		{"damaged header", "", "embedded", false, false, []byte("no header")},
		{"truncated plain table", "", "embedded", false, true, []byte("LTLD")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var keyPath string
			if tc.withKey {
				keyPath = filepath.Join(game, tc.name)
			}
			if tc.tableOverride != nil {
				if err := os.WriteFile(filepath.Join(tables, "dl_library.dl_typelib"), tc.tableOverride, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.body != "" {
				if err := os.WriteFile(keyPath, []byte(tc.body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			logPath := filepath.Join(t.TempDir(), "stderr")
			log, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			oldStderr := os.Stderr
			os.Stderr = log
			defer func() {
				os.Stderr = oldStderr
				log.Close()
			}()
			_, source, err := loadArmorSets(game, nil, func(stingray.Hash) string { return "" },
				func(stingray.ThinHash) string { return "" }, func(uint32) string { return "" }, keyPath)
			if err != nil || source != tc.want {
				t.Fatalf("source %q, error %v, expected %q", source, err, tc.want)
			}
			stderr, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(stderr), "[WARNING] using built-in armor tables:") != tc.warnFallback {
				t.Fatalf("wanted fallback warning: %v, stderr: %q", tc.warnFallback, stderr)
			}
			if !tc.warnFallback && len(stderr) != 0 {
				t.Fatalf("expected silent stderr, got %q", stderr)
			}
		})
	}
}
