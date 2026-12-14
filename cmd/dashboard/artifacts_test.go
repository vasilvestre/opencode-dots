package main

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// A real 1x1 transparent PNG, so the file server answers a real image content type.
const onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

// The team's images are served to the owner alone, only for image suffixes, and a directory
// never lists.
func TestTeamArtifactsServeOnlyImages(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(r.d.state, "team", "artifacts", "design", "ui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	png, err := base64.StdEncoding.DecodeString(onePixelPNG)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "home.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.html"), []byte("<p>x</p>"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := r.owner("/team/artifacts/design/ui/home.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("png = %d %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("content-type = %q, want image/png", ct)
	}

	if rec := r.owner("/team/artifacts/design/ui/secret.html"); rec.Code != http.StatusNotFound {
		t.Errorf("html = %d, want 404", rec.Code)
	}
	if rec := r.owner("/team/artifacts/design/ui/"); rec.Code != http.StatusNotFound {
		t.Errorf("directory = %d, want 404", rec.Code)
	}
	if rec := ask(r.h, "GET", "/team/artifacts/design/ui/home.png", "visitor", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no cookie = %d, want 401", rec.Code)
	}
}
