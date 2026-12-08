package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The channel is a JSONL any run appends to: a half-written line must not hide the
// messages around it, and the channel filter must not leak another channel.
func TestTeamChannelKeepsWhatWasSaid(t *testing.T) {
	d := &dash{state: t.TempDir()}
	for _, m := range []struct{ role, kind, body string }{
		{"lead", "say", "first"},
		{"back", "verdict", "second"},
	} {
		if err := d.appendTeamMessage("core", m.role, m.kind, "", m.body); err != nil {
			t.Fatalf("append %s: %v", m.role, err)
		}
	}
	f, err := os.OpenFile(filepath.Join(d.state, "team", "core.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"at":"2026-12-08T10:00:00Z","role":"bro`); err != nil {
		t.Fatal(err)
	}
	f.Close()

	got := d.readTeamMessages("core", time.Time{}, time.Time{})
	if len(got) != 2 {
		t.Fatalf("read %d messages, want 2: %+v", len(got), got)
	}
	if got[0].Body != "first" || got[1].Role != "back" {
		t.Fatalf("order or content lost: %+v", got)
	}
	if n := len(d.readTeamMessages("other", time.Time{}, time.Time{})); n != 0 {
		t.Fatalf("a channel filter returned %d messages", n)
	}
}
