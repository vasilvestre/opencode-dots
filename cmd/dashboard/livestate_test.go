package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiveStatePrefersPrState(t *testing.T) {
	dir := t.TempDir()
	if got := liveState(dir, "OPEN"); got != "OPEN" {
		t.Fatalf("no pr-state: got %q, want the snapshot", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "pr-state"), []byte("MERGED\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := liveState(dir, "OPEN"); got != "MERGED" {
		t.Fatalf("got %q, want MERGED", got)
	}
}
