package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xypwn/filediver/stingray"
)

type modFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
}
type installedMod struct {
	Patch string    `json:"patch"`
	Files []modFile `json:"files"`
	Error string    `json:"error,omitempty"`
}

func runMods(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("mods", flag.ContinueOnError)
	game := flags.String("game", "", "game directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *game == "" || flags.NArg() != 0 {
		return errors.New("usage: sdk-engine mods --game <game folder>")
	}
	mods, err := installedMods(*game)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(mods)
}

func installedMods(game string) ([]installedMod, error) {
	data := filepath.Join(game, "data")
	entries, err := os.ReadDir(data)
	if err != nil {
		return nil, err
	}
	mods := []installedMod{}
	for _, entry := range entries {
		archive, number, ok := strings.Cut(entry.Name(), ".patch_")
		if !ok || !stingray.IsArchiveMainName(archive) || number == "" || strings.Trim(number, "0123456789") != "" {
			continue
		}
		mod := installedMod{Patch: entry.Name(), Files: []modFile{}}
		if !entry.Type().IsRegular() {
			mod.Error = "patch must be a regular file"
		} else {
			files, err := readPatchContents(filepath.Join(data, entry.Name()), archive)
			if err != nil {
				mod.Error = err.Error()
			} else {
				mod.Files = files
			}
		}
		mods = append(mods, mod)
	}
	return mods, nil
}

func readPatchContents(path, archive string) ([]modFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not open patch")
	}
	defer file.Close()
	contents, err := stingray.LoadArchive(archive, file)
	if err != nil {
		return nil, err
	}
	files := make([]modFile, 0, len(contents.Files))
	for _, entry := range contents.Files {
		files = append(files, modFile{indexHash(entry.ID.Name), indexHash(entry.ID.Type)})
	}
	return files, nil
}
