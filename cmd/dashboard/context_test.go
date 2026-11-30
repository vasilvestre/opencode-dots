package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"name":"Perso","kind":"personal","checkout":"abc1234","build":"abc1234+"}`))
	}))
	defer up.Close()
	d := &dash{execDash: map[string]string{"b-up": up.URL, "a-down": "http://127.0.0.1:1"}}
	rec := httptest.NewRecorder()
	d.peersInfo(rec, httptest.NewRequest(http.MethodGet, "/api/peers", nil))
	var got []peer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if got[0].Label != "a-down" || got[0].Up {
		t.Fatalf("down peer: %+v", got[0])
	}
	if got[1] != (peer{Label: "b-up", Name: "Perso", Kind: "personal", Checkout: "abc1234", Build: "abc1234+", Up: true}) {
		t.Fatalf("up peer: %+v", got[1])
	}
}
