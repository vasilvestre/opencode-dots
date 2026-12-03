package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"opencode-dots/internal/atomicfile"
)

// /api/worker-local shows what this machine's own dots-worker saw and decides, never what the server
// configured: the worker writes ~/.config/dots/received.json (counts of jobs taken and left alone) and
// reads ~/.config/dots/skip (jobs it never claims). Nothing is sent to the server: a skipped job stays
// in the queue for another worker (ADR 0045: dots do not talk).

type workerSeen struct {
	Last    time.Time `json:"last"`
	Taken   int       `json:"taken"`
	Skipped int       `json:"skipped"`
}

func dotsConfigFile(name string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "dots", name)
}

func readSkip() []string {
	raw, _ := os.ReadFile(dotsConfigFile("skip"))
	out := []string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if f := strings.Fields(strings.ToLower(line)); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			out = append(out, strings.Join(f, " "))
		}
	}
	return out
}

func (d *dash) workerLocal(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		received := map[string]workerSeen{}
		if raw, err := os.ReadFile(dotsConfigFile("received.json")); err == nil {
			_ = json.Unmarshal(raw, &received)
		}
		writeJSON(w, map[string]any{"skip": readSkip(), "received": received})
	case http.MethodPost:
		var in struct {
			Repo     string `json:"repo"`
			Workflow string `json:"workflow"` // empty: every workflow of the repository
			Skip     bool   `json:"skip"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in) != nil || !repoNameRE.MatchString(in.Repo) || strings.ContainsAny(in.Workflow, " \n") {
			writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "send repo (owner/name), workflow (optional) and skip"})
			return
		}
		line := strings.ToLower(strings.TrimSpace(in.Repo + " " + in.Workflow))
		rules := slices.DeleteFunc(readSkip(), func(l string) bool { return l == line })
		if in.Skip {
			rules = append(rules, line)
		}
		body := "# Jobs this machine never claims, written by the dashboard. owner/name or owner/name workflow.\n" + strings.Join(rules, "\n") + "\n"
		path := dotsConfigFile("skip")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil || atomicfile.Write(path, []byte(body), 0o644) != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": "cannot write " + path})
			return
		}
		writeJSON(w, map[string]any{"skip": readSkip()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
