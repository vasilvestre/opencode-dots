package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkerLocalSkipsAndReadsWhatTheWorkerSaw(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "dots")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "received.json"), []byte(`{"acme/webapp review-pr":{"taken":3,"skipped":1}}`), 0o644)
	d := &dash{}
	post := func(body string) {
		rec := httptest.NewRecorder()
		d.workerLocal(rec, httptest.NewRequest(http.MethodPost, "/api/worker-local", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s -> %d %s", body, rec.Code, rec.Body)
		}
	}
	post(`{"repo":"Acme/WebApp","workflow":"review-pr","skip":true}`)
	post(`{"repo":"acme/api","skip":true}`)
	post(`{"repo":"acme/api","skip":false}`)
	rec := httptest.NewRecorder()
	d.workerLocal(rec, httptest.NewRequest(http.MethodGet, "/api/worker-local", nil))
	var got struct {
		Skip     []string
		Received map[string]workerSeen
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Skip) != 1 || got.Skip[0] != "acme/webapp review-pr" || got.Received["acme/webapp review-pr"].Taken != 3 {
		t.Errorf("got %+v", got)
	}
	bad := httptest.NewRecorder()
	d.workerLocal(bad, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"repo":"nope","skip":true}`)))
	if bad.Code != http.StatusBadRequest {
		t.Errorf("a bad name answered %d", bad.Code)
	}
}
