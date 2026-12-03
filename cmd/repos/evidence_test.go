package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceCommand(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "dots.db")
	prompt := filepath.Join(dir, "prompt.md")
	os.WriteFile(prompt, []byte("hello"), 0o600)
	ctx := context.Background()
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := evidenceCommand(ctx, &out, append(args, "-db", db))
		return out.String(), err
	}
	if _, err := run("record", "-repo", "o/a", "-run", "r1", "-workflow", "w", "-step", "fix", "-model", "m", "-provider", "p", "-file", prompt); err != nil {
		t.Fatal(err)
	}
	run("record", "-repo", "o/b", "-model", "other")
	out, err := run("export", "-repo", "o/a")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0]["bytes"] != float64(5) || rows[0]["model"] != "m" {
		t.Errorf("export = %s", out)
	}
	if strings.Contains(out, "other") || strings.Contains(out, "hello") {
		t.Errorf("export leaked another repository or the text: %s", out)
	}
	if _, err := run("export"); err == nil {
		t.Error("export without -repo was accepted")
	}
	if out, _ := run("prune", "-days", "1"); !strings.Contains(out, "dry run") {
		t.Errorf("prune without -apply = %q", out)
	}
}
