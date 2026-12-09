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
		if err := d.appendTeamMessage("core", m.role, m.kind, "", "", "", m.body); err != nil {
			t.Fatalf("append %s: %v", m.role, err)
		}
	}
	// The page writes the same shape as bin/team: an id, the member aimed at, the message answered.
	if err := d.appendTeamMessage("core", "front", "say", "owner/repo#7", "back", "x-1", "third"); err != nil {
		t.Fatal(err)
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
	if len(got) != 3 {
		t.Fatalf("read %d messages, want 3: %+v", len(got), got)
	}
	if got[0].Body != "first" || got[1].Role != "back" {
		t.Fatalf("order or content lost: %+v", got)
	}
	if got[2].ID == "" || got[2].To != "back" || got[2].ReplyTo != "x-1" {
		t.Fatalf("the address was lost: %+v", got[2])
	}
	if n := len(d.readTeamMessages("other", time.Time{}, time.Time{})); n != 0 {
		t.Fatalf("a channel filter returned %d messages", n)
	}
}

// The frame is a home directory holding the roster and prompts the owner tunes (docs/team.md).
// The page must show the roster in force, and fall back to the checkout when there is none.
func TestTeamRosterComesFromTheFrame(t *testing.T) {
	root, frame := t.TempDir(), t.TempDir()
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "team.yaml"), "channel: core\n")
	d := &dash{root: root}
	t.Setenv("DOTS_FRAME", frame)
	if got := d.readRoster().Channel; got != "core" {
		t.Fatalf("without a frame the channel is %q, want the checkout's core", got)
	}
	write(filepath.Join(frame, "team.yaml"), "channel: tuned\n")
	if got := d.readRoster().Channel; got != "tuned" {
		t.Fatalf("with a frame the channel is %q, want the frame's tuned", got)
	}
}
