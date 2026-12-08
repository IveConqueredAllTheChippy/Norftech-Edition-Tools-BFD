package hashes_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xypwn/filediver/hashes"
	"github.com/xypwn/filediver/stingray"
)

func checkHeader(t *testing.T, list string) {
	lines := strings.Split(list, "\n")
	require.GreaterOrEqual(t, len(lines), 3)
	require.Equal(t, "// SPDX-License-Identifier: GPL-3.0-or-later", lines[0])
	require.Equal(t, "// Copyright (C) 2026 IveConqueredAllTheChippy", lines[1])
	require.True(t, strings.HasPrefix(lines[2], "// Names found by name guessing."))
}

func TestNorftechNamesAreOnlyNamesAndNothingIsOverridden(t *testing.T) {
	checkHeader(t, hashes.NorftechNames)
	checkHeader(t, hashes.NorftechThinHashes)
	for _, list := range []string{hashes.NorftechNames, hashes.NorftechThinHashes} {
		for _, line := range strings.Split(list, "\n") {
			require.NotContains(t, line, "\t")
			require.NotContains(t, line, "\r")
			if !strings.HasPrefix(line, "//") {
				require.NotContains(t, line, " ", "a name has no spaces: %q", line)
			}
		}
	}
	names := hashes.ParseHashes(hashes.NorftechNames)
	thin := hashes.ParseHashes(hashes.NorftechThinHashes)
	require.NotEmpty(t, names)
	require.NotEmpty(t, thin)

	own := map[string]bool{}
	for _, name := range names {
		own[name] = true
	}
	known := map[uint64]bool{}
	for _, name := range hashes.ParseHashes(hashes.Hashes) {
		if !own[name] { // Hashes now holds his names too; only the others count as already named.
			known[stingray.Sum(name).Value] = true
		}
	}
	seen := map[uint64]bool{}
	for _, name := range names {
		last := name[strings.LastIndex(name, "/")+1:]
		require.NotContains(t, last, ".", "a path without an extension: %q", name)
		h := stingray.Sum(name).Value
		require.False(t, known[h], "a hash the engine's own list already names: %q", name)
		require.False(t, seen[h], "a hash named twice by the new list: %q", name)
		seen[h] = true
	}

	// No two different names in any shipped file share one 64-bit hash.
	owner := map[uint64]string{}
	for _, name := range hashes.ParseHashes(hashes.Hashes) {
		h := stingray.Sum(name).Value
		if other, ok := owner[h]; ok {
			require.Equal(t, other, name, "two names for one hash")
		}
		owner[h] = name
	}

	// With NORFTECH_NAMES_DUMP set, write every shipped name with both hashes for a second implementation to check.
	if path := os.Getenv("NORFTECH_NAMES_DUMP"); path != "" {
		var b strings.Builder
		for _, name := range hashes.ParseHashes(hashes.Hashes) {
			h := stingray.Sum(name)
			fmt.Fprintf(&b, "full\t%016x\t%08x\t%s\n", h.Value, h.Thin().Value, name)
		}
		for _, name := range hashes.ParseHashes(hashes.ThinHashes) {
			h := stingray.Sum(name)
			fmt.Fprintf(&b, "thin\t%016x\t%08x\t%s\n", h.Value, h.Thin().Value, name)
		}
		require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))
	}
}

func TestEveryShippedNameIsReadThroughTheExportedLists(t *testing.T) {
	full := map[string]bool{}
	for _, name := range hashes.ParseHashes(hashes.Hashes) {
		full[name] = true
	}
	for _, name := range hashes.ParseHashes(hashes.NorftechNames) {
		require.True(t, full[name], "missing from ParseHashes(Hashes): %q", name)
	}
	thin := map[string]bool{}
	for _, name := range hashes.ParseHashes(hashes.ThinHashes) {
		thin[name] = true
	}
	for _, name := range hashes.ParseHashes(hashes.NorftechThinHashes) {
		require.True(t, thin[name], "missing from ParseHashes(ThinHashes): %q", name)
	}
	// The lists keep both parts: upstream's names are still there.
	require.Greater(t, len(full), len(hashes.ParseHashes(hashes.NorftechNames))+1000)
}
