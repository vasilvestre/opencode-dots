package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArtifactsServeItemRecords(t *testing.T) {
	d := &dash{state: t.TempDir()}
	dir := filepath.Join(d.state, "items")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "a__b__7.json"), []byte(`{"repo":"a/b","num":"7","kind":"issue","state":"CLOSED","title":"t"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{}`), 0o644)
	rec := httptest.NewRecorder()
	d.artifacts(rec, httptest.NewRequest(http.MethodGet, "/api/artifacts", nil))
	if body := rec.Body.String(); !strings.Contains(body, `"num":"7"`) || !strings.Contains(body, `"state":"CLOSED"`) || strings.Count(body, `"repo":"a/b"`) != 1 {
		t.Fatalf("items = %s", body)
	}
}
