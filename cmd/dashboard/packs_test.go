package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePack(t *testing.T, root, name, manifest string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkflowsListMergesInstalledPacks(t *testing.T) {
	awfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/workflows" {
			t.Errorf("awf asked for %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"body":{"workflows":[{"name":"ask-pr","scope":"global","version":"1.0.0"},{"name":"acme/classify-item","scope":"acme","workflow":"classify-item"}]}}`)
	}))
	defer awfSrv.Close()

	packs := t.TempDir()
	writePack(t, packs, "acme", "name: acme\nversion: 0.5.0\nworkflows:\n  - reply-pr\n  - classify-item\n  - ../escape\n  - missing\n", map[string]string{
		"workflows/reply-pr.yaml":     "name: reply-pr\nversion: \"1.0.0\"\ndescription: reply to a review\n",
		"workflows/classify-item.yaml": "name: classify-item\nversion: \"2.0.0\"\n",
	})
	writePack(t, packs, "other", "name: other\nversion: 0.4.0\nworkflows:\n  - reply-pr\n", map[string]string{
		"workflows/reply-pr.yaml": "name: reply-pr\nversion: \"1.1.0\"\n",
	})
	t.Setenv("DOTS_PACK_DIR", packs)
	t.Setenv("DOTS_PACK", "acme")
	t.Setenv("DOTS_PACK_CONF", filepath.Join(t.TempDir(), "pack.env"))

	d := &dash{awf: awfSrv.URL, state: t.TempDir()}
	target, _ := url.Parse(awfSrv.URL)
	mux := routes(d, filepath.Join(t.TempDir(), "index.html"), httputil.NewSingleHostReverseProxy(target))
	rec := ask(mux, "GET", "/awf/api/workflows", "owner", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /awf/api/workflows = %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Body struct {
			Workflows []workflowSummary `json:"workflows"`
		} `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("answer is not JSON: %v", err)
	}
	if len(out.Body.Workflows) != 4 {
		t.Fatalf("workflows = %+v, want 4", out.Body.Workflows)
	}
	byKey := map[string]workflowSummary{}
	for _, wf := range out.Body.Workflows {
		byKey[wf.Scope+"/"+wf.Name] = wf
	}
	if wf := byKey["acme/reply-pr"]; wf.Source != "pack" || wf.Version != "1.0.0" || wf.Description != "reply to a review" {
		t.Fatalf("acme reply-pr = %+v", wf)
	}
	if wf := byKey["other/reply-pr"]; wf.Source != "pack" || wf.Version != "1.1.0" {
		t.Fatalf("other reply-pr = %+v", wf)
	}
	if wf := byKey["acme/classify-item"]; wf.Source != "pack" || wf.Version != "2.0.0" {
		t.Fatalf("acme classify-item = %+v", wf)
	}
	if wf := byKey["global/ask-pr"]; wf.Source != "" || wf.Scope != "global" {
		t.Fatalf("global ask-pr = %+v", wf)
	}
	if _, ok := byKey["acme/../escape"]; ok {
		t.Fatal("a manifest path escaped into the list")
	}
	if _, ok := byKey["acme/missing"]; ok {
		t.Fatal("a missing workflow file was listed")
	}
	if out.Body.Workflows[2].Scope != "acme" || out.Body.Workflows[3].Scope != "other" {
		t.Fatalf("duplicate names = %+v, want the active pack first", out.Body.Workflows[2:])
	}
}

func TestWorkflowsListReportsWhenAwfIsDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	d := &dash{awf: url, state: t.TempDir()}
	rec := httptest.NewRecorder()
	d.workflowsList(rec, httptest.NewRequest(http.MethodGet, "/awf/api/workflows", nil))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "awf unreachable") {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
}