package main

import (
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
