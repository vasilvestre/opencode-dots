package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// mergedRows reads the Repos config with this machine's file and returns the rows by name.
func mergedRows(t *testing.T, d *dash) (*reposConfig, map[string]repoRow) {
	t.Helper()
	cfg, err := d.readReposConfig(httptest.NewRequest(http.MethodGet, "/api/repos/config", nil))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]repoRow{}
	for _, r := range cfg.Repos {
		rows[r.Name] = r
	}
	return cfg, rows
}

func TestReposConfigMergesTheInstances(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/repos/names":
			w.Write([]byte(`["acme/shared","acme/remote"]`))
		case "/api/repos/config":
			w.Write([]byte(`{"repos":[{"name":"acme/remote","features":{"review":{"on":true}},"provider":"opencode","runs_on":"server"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "repos.yaml"), []byte("version: 1\nsettings:\n  executors:\n    server: "+remote.URL+"\nrepos:\n  acme/shared:\n    reply: true\n  acme/local:\n    review: true\n"), 0o644)
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".config", "dots"), 0o755)
	os.WriteFile(filepath.Join(home, ".config", "dots", "served"), []byte("acme/served\n"), 0o644)
	t.Setenv("HOME", home)

	d := &dash{root: root, state: t.TempDir(), execDash: map[string]string{"server": remote.URL}}
	cfg, rows := mergedRows(t, d)

	if got := rows["acme/local"].Origins; !slices.Equal(got, []string{"local"}) {
		t.Fatalf("a local row carries %v", got)
	}
	if got := rows["acme/shared"].Origins; !slices.Equal(got, []string{"local", "server"}) {
		t.Fatalf("a row on both machines carries %v", got)
	}
	if got := rows["acme/served"].Origins; !slices.Equal(got, []string{"worker"}) {
		t.Fatalf("a row only the worker serves carries %v", got)
	}
	remoteRow, ok := rows["acme/remote"]
	if !ok {
		t.Fatalf("the remote repository is missing from %v", rows)
	}
	if !slices.Equal(remoteRow.Origins, []string{"server"}) {
		t.Fatalf("a remote row carries %v", remoteRow.Origins)
	}
	if !remoteRow.Features["review"].On {
		t.Fatalf("the remote row lost its features: %+v", remoteRow.Features)
	}
	if len(remoteRow.Features) != len(toggles) {
		t.Fatalf("the remote row has %d switches, the page reads %d", len(remoteRow.Features), len(toggles))
	}
	if len(cfg.Instances) != 1 || cfg.Instances[0].Name != "server" || !cfg.Instances[0].Up || cfg.Instances[0].URL != remote.URL {
		t.Fatalf("instances = %+v", cfg.Instances)
	}
}

func TestAnInstanceThatDoesNotAnswerIsUnreachable(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer slow.Close()

	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "repos.yaml"), []byte("version: 1\nsettings:\n  executors:\n    server: "+slow.URL+"\nrepos:\n  acme/local:\n    review: true\n"), 0o644)
	t.Setenv("HOME", t.TempDir())

	d := &dash{root: root, state: t.TempDir(), execDash: map[string]string{"server": slow.URL}}
	start := time.Now()
	cfg, rows := mergedRows(t, d)
	if waited := time.Since(start); waited > remoteReposTimeout+time.Second {
		t.Fatalf("the page waited %v on one instance", waited)
	}
	if len(cfg.Instances) != 1 || cfg.Instances[0].Up {
		t.Fatalf("instances = %+v", cfg.Instances)
	}
	if len(rows) != 1 || !slices.Equal(rows["acme/local"].Origins, []string{"local"}) {
		t.Fatalf("an unreachable instance changed the local rows: %v", rows)
	}
}
