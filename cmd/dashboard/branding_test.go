package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func brandingRequest(d *dash, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	d.brandingInfo(rec, req)
	return rec
}

func logoRequest(d *dash, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	d.brandingLogo(rec, req)
	return rec
}

func TestBrandingDefaults(t *testing.T) {
	d := &dash{root: t.TempDir()}
	rec := brandingRequest(d, http.MethodGet, "/api/branding")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET returned %d: %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"name":"dots"}` {
		t.Fatalf("GET returned %q", got)
	}
	if rec := brandingRequest(d, http.MethodPost, "/api/branding"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST returned %d", rec.Code)
	}
}

func TestBrandingConfigAndLogo(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, brandingDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, brandingDir, "logo.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, brandingDir, "logo-light.png"), []byte("png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := `{"name":" Acme ","accent":"#f29e19","accent_light":"#b45309","logo":"logo.svg","logo_light":"logo-light.png"}`
	if err := os.WriteFile(filepath.Join(root, brandingConfigFile), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &dash{root: root}

	rec := brandingRequest(d, http.MethodGet, "/api/branding")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET returned %d: %s", rec.Code, rec.Body)
	}
	want := `{"name":"Acme","accent":"#f29e19","accent_light":"#b45309","logo":"/branding/logo","logo_light":"/branding/logo-light"}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("GET returned %q, want %q", got, want)
	}

	rec = logoRequest(d, "/branding/logo")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("logo = %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	rec = logoRequest(d, "/branding/logo-light")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "png-bytes" {
		t.Fatalf("light logo = %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
}

func TestBrandingRefusesUnsafeValues(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, brandingDir), 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(root, "secret.svg")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := `{"name":"Acme","accent":"red","accent_light":"#12345","logo":"../secret.svg","logo_light":"missing.svg"}`
	if err := os.WriteFile(filepath.Join(root, brandingConfigFile), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &dash{root: root}

	rec := brandingRequest(d, http.MethodGet, "/api/branding")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET returned %d: %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"name":"Acme"}` {
		t.Fatalf("GET returned %q", got)
	}
	if rec := logoRequest(d, "/branding/logo"); rec.Code != http.StatusNotFound {
		t.Fatalf("traversal logo returned %d", rec.Code)
	}
	if rec := logoRequest(d, "/branding/logo-light"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing logo returned %d", rec.Code)
	}
}

func TestBrandingNameIsBounded(t *testing.T) {
	root := t.TempDir()
	name := strings.Repeat("a", maxBrandName+10)
	if err := os.WriteFile(filepath.Join(root, brandingConfigFile), []byte(`{"name":"`+name+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := readBranding(root)
	if len([]rune(cfg.Name)) != maxBrandName {
		t.Fatalf("name length = %d, want %d", len([]rune(cfg.Name)), maxBrandName)
	}
}
