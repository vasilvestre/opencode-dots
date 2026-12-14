package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"opencode-dots/internal/store"
)

// The launcher lists what it can point at: the Jira tickets the poller recorded, then the open
// issues, then the open pull requests, from one call.
func TestPickListsTicketsThenIssuesThenPulls(t *testing.T) {
	r := newRig(t)
	gh := filepath.Join(t.TempDir(), "gh")
	script := `#!/bin/sh
case "$1" in
  issue) echo '[{"number":12,"title":"Broken checkout"}]' ;;
  pr) echo '[{"number":27,"title":"fix: checkout"}]' ;;
  *) echo '[]' ;;
esac
`
	if err := os.WriteFile(gh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r.d.gh = gh
	if err := os.WriteFile(filepath.Join(r.d.root, "repos.yaml"),
		[]byte("version: 1\nrepos:\n  "+openRepo+":\n    jira: BAP\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(filepath.Join(r.d.state, "dots.db"))
	if err != nil {
		t.Fatal(err)
	}
	project, _, err := st.UpsertProject(ctx, "default", openRepo, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := st.EnsureActor(ctx, store.Actor{Kind: "bot", DisplayName: "dots"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"jira:BAP-11", "jira:BAP-13", "jira:SMSP-140"} {
		_, _, err := st.RecordSourced(ctx, store.Sourced{ProjectID: project.ID, Ref: ref, Title: "T " + ref,
			Payload: json.RawMessage(`{}`), SourceEvent: ref, Kind: "jira", ActorID: actor.ID})
		if err != nil {
			t.Fatal(err)
		}
	}
	st.Close()

	var got struct {
		Repo    string       `json:"repo"`
		Targets []pickTarget `json:"targets"`
		Notes   []string     `json:"notes"`
	}
	rec := r.owner("/api/pick?repo=" + openRepo)
	if rec.Code != 200 {
		t.Fatalf("pick = %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Repo != openRepo || len(got.Notes) != 0 {
		t.Fatalf("repo=%q notes=%v", got.Repo, got.Notes)
	}
	want := []string{"ticket", "ticket", "issue", "pr"}
	if len(got.Targets) != len(want) {
		t.Fatalf("targets = %+v", got.Targets)
	}
	for i, kind := range want {
		if got.Targets[i].Kind != kind {
			t.Fatalf("target %d = %s %s, want kind %s", i, got.Targets[i].Kind, got.Targets[i].Ref, kind)
		}
	}
	seen := map[string]bool{}
	for _, tk := range got.Targets[:2] {
		seen[tk.Ref] = true
	}
	if !seen["BAP-11"] || !seen["BAP-13"] || seen["SMSP-140"] {
		t.Fatalf("tickets = %+v", got.Targets[:2])
	}
	if got.Targets[2].Ref != "#12" || got.Targets[2].Num != 12 || got.Targets[2].Title != "Broken checkout" {
		t.Fatalf("issue = %+v", got.Targets[2])
	}
	if got.Targets[3].Ref != "#27" || got.Targets[3].Num != 27 {
		t.Fatalf("pull = %+v", got.Targets[3])
	}

	if rec := r.owner("/api/pick?repo=not-a-repo"); rec.Code != 400 {
		t.Fatalf("bad repo = %d", rec.Code)
	}
	r.signIn()
	if rec := r.visitor("/api/pick?repo=" + openRepo); rec.Code != 403 {
		t.Fatalf("visitor = %d %s", rec.Code, rec.Body)
	}
}

// The run dialog the launcher opens gets the repository's own inputs, which tend.list carries for bin/run:
// without them a launch from the page runs a ticket with no ceiling and no verify block.
func TestPickCarriesTheRunDefaults(t *testing.T) {
	r := newRig(t)
	gh := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\necho '[]'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.d.gh = gh
	lines := "# generated\nother/repo false autonomy=auto\n" + openRepo + " false autonomy=act identity=signed verify=Zm9v\n"
	if err := os.WriteFile(filepath.Join(r.d.root, "tend.list"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Defaults map[string]string `json:"defaults"`
	}
	rec := r.owner("/api/pick?repo=" + openRepo)
	if rec.Code != 200 {
		t.Fatalf("pick = %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Defaults["verify"] != "Zm9v" || got.Defaults["autonomy"] != "act" || got.Defaults["identity"] != "signed" {
		t.Fatalf("defaults = %v", got.Defaults)
	}
	if len(got.Defaults) != 3 {
		t.Fatalf("defaults = %v", got.Defaults)
	}
}

// A failing gh loses that half of the list and says why; the rest still arrives.
func TestPickSurvivesGhFailure(t *testing.T) {
	r := newRig(t)
	gh := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\necho 'authentication required' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.d.gh = gh
	var got struct {
		Targets []pickTarget `json:"targets"`
		Notes   []string     `json:"notes"`
	}
	rec := r.owner("/api/pick?repo=" + openRepo)
	if rec.Code != 200 {
		t.Fatalf("pick = %d %s", rec.Code, rec.Body)
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.Targets) != 0 || len(got.Notes) != 2 {
		t.Fatalf("targets=%+v notes=%v", got.Targets, got.Notes)
	}
}
