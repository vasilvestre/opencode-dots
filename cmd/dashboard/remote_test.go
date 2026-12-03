package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoteRunsKeepLastSeenWhenExecutorIsDown(t *testing.T) {
	var up = true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		switch r.URL.Path {
		case "/api/executions":
			w.Write([]byte(`{"body":{"executions":[{"execution_id":"e1","workflow_name":"fix-issue","status":"running","started_at":"2026-11-26T18:47:52.4+01:00"}]}}`))
		case "/api/history":
			w.Write([]byte(`{"body":{"entries":[{"id":"h1","workflow_name":"fix-issue","status":"completed","started_at":"2026-11-26T18:47:52.9+01:00"}]}}`))
		}
	}))
	defer srv.Close()

	root, state := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(root, "repos.yaml"), []byte("version: 1\nsettings:\n  executors:\n    workstation: "+srv.URL+"\nrepos:\n  a/b:\n    executor: workstation\n    fix_issue: true\n"), 0o644)
	d := &dash{root: root, state: state}

	d.pollExecutors()
	snap := d.remote["workstation"]
	if !snap.Up || len(snap.Entries) != 1 || snap.Entries[0]["execution_id"] != "e1" {
		t.Fatalf("snapshot = %+v", snap)
	}

	up = false
	d.remoteAt = d.remoteAt.AddDate(0, 0, -1)
	d.pollExecutors()
	snap = d.remote["workstation"]
	if snap.Up || len(snap.Entries) != 1 {
		t.Fatalf("down executor lost its last runs: %+v", snap)
	}

	// A restart reads the file back.
	d2 := &dash{root: root, state: state}
	if got := d2.loadSnapshot("workstation"); len(got.Entries) != 1 {
		t.Fatalf("snapshot not persisted: %+v", got)
	}
	if got := tagged(snap.Executions[0], "workstation", false); got["status"] != "unknown" {
		t.Fatalf("stale running run = %v", got["status"])
	}
}

func TestInterruptedRunAppearsOnceTheExecutorAnswersAgain(t *testing.T) {
	var running, up = true, true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		switch r.URL.Path {
		case "/api/executions":
			if running {
				w.Write([]byte(`{"body":{"executions":[{"execution_id":"e1","workflow_name":"fix-issue","status":"running","started_at":"2026-11-26T18:47:52.4+01:00"}]}}`))
			} else {
				w.Write([]byte(`{"body":{"executions":[]}}`))
			}
		case "/api/history":
			w.Write([]byte(`{"body":{"entries":[]}}`))
		}
	}))
	defer srv.Close()

	root, state := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(root, "repos.yaml"), []byte("version: 1\nsettings:\n  executors:\n    workstation: "+srv.URL+"\nrepos:\n  a/b:\n    executor: workstation\n    fix_issue: true\n"), 0o644)
	d := &dash{root: root, state: state}
	poll := func() {
		d.remoteAt = time.Time{}
		d.pollExecutors()
	}

	poll()
	if snap := d.remote["workstation"]; !snap.Up || len(snap.Executions) != 1 {
		t.Fatalf("first poll = %+v", snap)
	}
	up = false
	poll()
	if snap := d.remote["workstation"]; snap.Up || len(snap.Executions) != 1 || snap.Executions[0]["status"] != "running" {
		t.Fatalf("a blip changed the stored run: %+v", snap)
	}
	up, running = true, false
	poll()
	snap := d.remote["workstation"]
	if !snap.Up {
		t.Fatal("executor did not answer again")
	}
	if len(snap.Entries) != 1 || snap.Entries[0]["status"] != "failed" || snap.Entries[0]["error"] != "interrupted by a restart of workstation" {
		t.Fatalf("interrupted run = %+v", snap.Entries)
	}
	poll()
	if got := d.remote["workstation"].Entries; len(got) != 1 {
		t.Fatalf("interrupted run drawn twice: %+v", got)
	}
}

func TestViaExecutorServesTheExecutorsLog(t *testing.T) {
	exec := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("log of " + r.URL.Query().Get("id")))
	}))
	defer exec.Close()
	id := "aaaabbbb-1234-1234-1234-123456789012"
	d := &dash{state: t.TempDir(), execDash: parseExecutorDashboards("workstation=" + exec.URL + ",bad=nope"),
		remote: map[string]remoteSnapshot{"workstation": {Executions: []map[string]any{{"execution_id": id}}}}}
	local := func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("local")) }
	get := func() string {
		rec := httptest.NewRecorder()
		d.viaExecutor(local)(rec, httptest.NewRequest(http.MethodGet, "/api/log?id="+id, nil))
		return rec.Body.String()
	}
	if got := get(); got != "log of "+id {
		t.Fatalf("remote run served %q", got)
	}
	os.MkdirAll(filepath.Join(d.state, "logs"), 0o755)
	os.WriteFile(filepath.Join(d.state, "logs", id+".jsonl"), []byte("x"), 0o644)
	if got := get(); got != "local" {
		t.Fatalf("a run with a local log must stay local, got %q", got)
	}
	if len(d.execDash) != 1 {
		t.Fatalf("invalid address kept: %v", d.execDash)
	}
}

func TestPriceRemoteCopiesCostAndTarget(t *testing.T) {
	dash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"execution_id":"e1","cost":0.42,"repo":"a/b","pr":"7","issue":"7","provider":"claude","route":"owned"}]`))
	}))
	defer dash.Close()
	s := &remoteSnapshot{Entries: []map[string]any{{"execution_id": "e1"}, {"execution_id": "e2"}}}
	priceRemote(s, dash.URL)
	e := s.Entries[0]
	if e["cost"] != 0.42 || e["target"] != "a/b#7" || e["kind"] != "issue" || e["provider"] != "claude" {
		t.Fatalf("entry = %v", e)
	}
	if _, ok := s.Entries[1]["cost"]; ok {
		t.Fatal("an unknown run got a price")
	}
}
