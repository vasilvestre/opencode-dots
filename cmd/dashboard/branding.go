package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Local, gitignored branding for one dashboard instance (a company or a white-label customer).
// The repository stays generic; the server owns the name, logo files and accent colors.
const (
	brandingConfigFile = "branding.json"
	brandingDir        = "branding"
	defaultBrandName   = "dots"
	maxBrandName       = 80
)

var (
	brandColorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	brandLogoRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.(?:svg|png|webp|jpe?g)$`)
)

var brandLogoTypes = map[string]string{
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".webp": "image/webp",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
}

type brandingConfig struct {
	Name        string `json:"name,omitempty"`
	Accent      string `json:"accent,omitempty"`
	AccentLight string `json:"accent_light,omitempty"`
	Logo        string `json:"logo,omitempty"`
	LogoLight   string `json:"logo_light,omitempty"`
}

type brandingInfo struct {
	Name        string `json:"name"`
	Accent      string `json:"accent,omitempty"`
	AccentLight string `json:"accent_light,omitempty"`
	Logo        string `json:"logo,omitempty"`
	LogoLight   string `json:"logo_light,omitempty"`
}

func readBranding(root string) brandingConfig {
	var cfg brandingConfig
	loadJSON(filepath.Join(root, brandingConfigFile), &cfg)
	cfg.Name = strings.TrimSpace(cfg.Name)
	if cfg.Name == "" {
		cfg.Name = defaultBrandName
	}
	if utf8.RuneCountInString(cfg.Name) > maxBrandName {
		cfg.Name = string([]rune(cfg.Name)[:maxBrandName])
	}
	cfg.Accent = brandColor(cfg.Accent)
	cfg.AccentLight = brandColor(cfg.AccentLight)
	cfg.Logo = brandLogoFile(cfg.Logo)
	cfg.LogoLight = brandLogoFile(cfg.LogoLight)
	return cfg
}

func brandColor(color string) string {
	color = strings.TrimSpace(color)
	if !brandColorRE.MatchString(color) {
		return ""
	}
	return color
}

func brandLogoFile(name string) string {
	name = strings.TrimSpace(name)
	if !brandLogoRE.MatchString(name) {
		return ""
	}
	return name
}

// brandLogoPath returns the resolved path only when the configured logo is a
// regular file inside root/branding. A symlink cannot escape the directory.
func brandLogoPath(root, name string) (string, bool) {
	if brandLogoFile(name) == "" {
		return "", false
	}
	dir, err := filepath.EvalSymlinks(filepath.Join(root, brandingDir))
	if err != nil {
		return "", false
	}
	path, err := filepath.EvalSymlinks(filepath.Join(dir, name))
	if err != nil || !strings.HasPrefix(path, dir+string(os.PathSeparator)) {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return path, true
}

func (d *dash) brandingInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONStatus(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET only"})
		return
	}
	cfg := readBranding(d.root)
	info := brandingInfo{Name: cfg.Name, Accent: cfg.Accent, AccentLight: cfg.AccentLight}
	if _, ok := brandLogoPath(d.root, cfg.Logo); ok {
		info.Logo = "/branding/logo"
	}
	if _, ok := brandLogoPath(d.root, cfg.LogoLight); ok {
		info.LogoLight = "/branding/logo-light"
	}
	writeJSON(w, info)
}

func (d *dash) brandingLogo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cfg := readBranding(d.root)
	name := cfg.Logo
	if r.URL.Path == "/branding/logo-light" && cfg.LogoLight != "" {
		name = cfg.LogoLight
	}
	path, ok := brandLogoPath(d.root, name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, path, brandLogoTypes[strings.ToLower(filepath.Ext(name))])
}
