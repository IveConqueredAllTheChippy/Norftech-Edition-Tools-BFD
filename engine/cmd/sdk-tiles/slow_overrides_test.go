package main

import "testing"

func TestSlowOverridesParse(t *testing.T) {
	got := parseSlowOverrides("# comment\n\n0123456789abcdef a note\nnot-a-hash x\n../../etc/passwd\nABCDEF0123456789\nfedcba9876543210")
	if len(got) != 2 || !got["0123456789abcdef"] || !got["fedcba9876543210"] {
		t.Errorf("parsed %v: want the two valid lowercase hashes only", got)
	}
}

func TestShippedSlowOverridesAreValidHashes(t *testing.T) {
	if len(slowOverrides) < 5 {
		t.Fatalf("only %d overrides parsed from the shipped file", len(slowOverrides))
	}
	if !slowOverrides["48d71ca5d261c852"] {
		t.Error("the cyborg assembly site must be an override")
	}
}
