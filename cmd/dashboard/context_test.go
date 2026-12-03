package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContextInfo(t *testing.T) {
	d := &dash{}
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		d.contextInfo(rec, httptest.NewRequest(http.MethodGet, "/api/context", nil))
		return rec
	}
	t.Setenv("DOTS_CONTEXT_NAME", "")
	if rec := get(); rec.Code != http.StatusNotFound {
		t.Fatalf("no name: %d, want 404", rec.Code)
	}
	t.Setenv("DOTS_CONTEXT_NAME", "<script>")
	if rec := get(); rec.Code != http.StatusNotFound {
		t.Fatalf("unusable name: %d, want 404", rec.Code)
	}
	t.Setenv("DOTS_CONTEXT_NAME", "Acme client")
	t.Setenv("DOTS_CONTEXT_KIND", "client")
	if body := get().Body.String(); !strings.Contains(body, `"name":"Acme client"`) || !strings.Contains(body, `"kind":"client"`) {
		t.Fatalf("body %s", body)
	}
	t.Setenv("DOTS_CONTEXT_KIND", "nonsense")
	if body := get().Body.String(); !strings.Contains(body, `"kind":"personal"`) {
		t.Fatalf("unknown kind should be personal: %s", body)
	}
}

func TestPeersInfo(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer up.Close()
	quiet := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/context":
			w.Write([]byte(`{"name":"Perso","kind":"personal","checkout":"abc1234","build":"abc1234+"}`))
		case "/api/home":
			w.Write([]byte(`[{"repo":"a/b","runs7d":2,"held":1,"notes":3},{"repo":"c/d","runs7d":1}]`))
		case "/api/autonomy":
			w.Write([]byte(`{"held":[{"action":"comment"},{"action":"file-issue"}],"notes":[],"released":[]}`))
		case "/api/remote-runs":
			// The executors' runs are another machine's work, not this peer's counts.
			w.Write([]byte(`{"executors":[],"executions":[{"status":"running"},{"status":"running"}],"entries":[{"status":"failed","started_at":"` + time.Now().UTC().Format(time.RFC3339) + `"},{"status":"failed","started_at":"` + time.Now().UTC().Format(time.RFC3339) + `"}]}`))
		case "/awf/api/executions":
			w.Write([]byte(`{"body":{"executions":[{"status":"running"}]}}`))
		case "/awf/api/history":
			w.Write([]byte(`{"body":{"entries":[{"status":"failed","started_at":"` + time.Now().UTC().Format(time.RFC3339) + `"},{"status":"failed","started_at":"2020-01-01T00:00:00Z"}]}}`))
		}
	})
	up.Config.Handler = quiet
	d := &dash{state: t.TempDir(), execDash: map[string]string{"b-up": up.URL, "a-down": "http://127.0.0.1:1"}}
	rec := httptest.NewRecorder()
	d.peersInfo(rec, httptest.NewRequest(http.MethodGet, "/api/peers", nil))
	var got []peer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if got[0].Label != "a-down" || got[0].Up || got[0].Summary != nil {
		t.Fatalf("down peer: %+v", got[0])
	}
	want := peerSummary{Runs7d: 3, Running: 1, Failed: 1, Held: 2, Notes: 3, Comments: 1, Problems: 1}
	if got[1].Name != "Perso" || got[1].Kind != "personal" || got[1].Checkout != "abc1234" || got[1].Build != "abc1234+" || !got[1].Up || got[1].Summary == nil || *got[1].Summary != want || got[1].Checked == "" {
		t.Fatalf("up peer: %+v", got[1])
	}

	// The peer goes down: the numbers it last answered stay, with the time they were read.
	up.Close()
	kept := got[1]
	rec = httptest.NewRecorder()
	d.peersInfo(rec, httptest.NewRequest(http.MethodGet, "/api/peers", nil))
	got = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("body after the peer went down %s: %v", rec.Body, err)
	}
	if got[1].Up || got[1].Summary == nil || *got[1].Summary != want || got[1].Checked != kept.Checked {
		t.Fatalf("down peer lost its last counts: %+v", got[1])
	}
}

func TestPeersInfoUpWithoutCounts(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/context" {
			w.Write([]byte(`{"name":"Perso","kind":"personal"}`))
			return
		}
		http.Error(w, "busy", http.StatusInternalServerError)
	}))
	defer up.Close()
	state := t.TempDir()
	if err := os.MkdirAll(filepath.Join(state, "contexts"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := `{"summary":{"runs7d":4},"checked":"2020-01-01T00:00:00Z"}`
	if err := os.WriteFile(filepath.Join(state, "contexts", "c-up.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &dash{state: state, execDash: map[string]string{"c-up": up.URL}}
	rec := httptest.NewRecorder()
	d.peersInfo(rec, httptest.NewRequest(http.MethodGet, "/api/peers", nil))
	var got []peer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if !got[0].Up || got[0].Summary != nil || got[0].Checked != "" {
		t.Fatalf("an up peer that answers no counts must not show stale ones: %+v", got[0])
	}
}

func TestPeersInfoUsesQueueWhenAWFIsDown(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/context":
			w.Write([]byte(`{"name":"Perso","kind":"personal"}`))
		case "/api/home":
			w.Write([]byte(`[{"repo":"a/b","runs7d":2,"held":1,"notes":3}]`))
		case "/api/autonomy":
			w.Write([]byte(`{"held":[{"action":"comment"},{"action":"file-issue"}],"notes":[],"released":[]}`))
		case "/awf/api/executions", "/awf/api/history":
			http.Error(w, "awf restarting", http.StatusInternalServerError)
		case "/queue/api/executions":
			w.Write([]byte(`{"body":{"executions":[{"status":"running"},{"status":"running"}]}}`))
		case "/queue/api/history":
			w.Write([]byte(`{"body":{"entries":[{"status":"failed","started_at":"` + now + `"},{"status":"failed","started_at":"2020-01-01T00:00:00Z"}]}}`))
		}
	}))
	defer up.Close()
	d := &dash{state: t.TempDir(), execDash: map[string]string{"workers": up.URL}}
	rec := httptest.NewRecorder()
	d.peersInfo(rec, httptest.NewRequest(http.MethodGet, "/api/peers", nil))
	var got []peer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	want := peerSummary{Runs7d: 2, Running: 2, Failed: 1, Held: 2, Notes: 3, Comments: 1, Problems: 1}
	if !got[0].Up || got[0].Summary == nil || *got[0].Summary != want || got[0].Checked == "" {
		t.Fatalf("a stopped awf must keep the dashboard counts and add the queue's: %+v", got[0])
	}
}

func TestPeersInfoKeepsDashboardCountsWithoutRuns(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/context":
			w.Write([]byte(`{"name":"Perso","kind":"personal"}`))
		case "/api/home":
			w.Write([]byte(`[{"repo":"a/b","runs7d":2,"held":1,"notes":3}]`))
		case "/api/autonomy":
			w.Write([]byte(`{"held":[{"action":"comment"},{"action":"file-issue"}],"notes":[],"released":[]}`))
		default:
			http.Error(w, "no runs here", http.StatusInternalServerError)
		}
	}))
	defer up.Close()
	d := &dash{state: t.TempDir(), execDash: map[string]string{"quiet": up.URL}}
	rec := httptest.NewRecorder()
	d.peersInfo(rec, httptest.NewRequest(http.MethodGet, "/api/peers", nil))
	var got []peer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	want := peerSummary{Runs7d: 2, Held: 2, Notes: 3, Comments: 1, Problems: 1}
	if !got[0].Up || got[0].Summary == nil || *got[0].Summary != want || got[0].Checked == "" {
		t.Fatalf("unavailable run sources must not drop the dashboard counts: %+v", got[0])
	}
}
