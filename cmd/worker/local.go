package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"opencode-dots/internal/atomicfile"
)

// What this machine decides for itself, and what it saw, never what it tells the server: the server
// is not told about a skip, so the job stays for another worker or expires (ADR 0045: dots do not talk).

// skipRules reads the skip file: one `owner/name` (every job of the repository) or `owner/name workflow`
// per line, `#` for comments. A job that matches is never claimed by this worker.
func skipRules(path string) map[string]bool {
	rules := map[string]bool{}
	raw, err := os.ReadFile(path)
	if path == "" || err != nil {
		return rules
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if f := strings.Fields(strings.ToLower(line)); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			rules[strings.Join(f, " ")] = true
		}
	}
	return rules
}

func skipped(rules map[string]bool, repo, workflow string) bool {
	repo = strings.ToLower(repo)
	return rules[repo] || rules[repo+" "+strings.ToLower(workflow)]
}

// seen is what the server sent this machine for one repository and workflow.
type seen struct {
	Last    time.Time `json:"last"`    // the last job taken or skipped
	Taken   int       `json:"taken"`   // jobs this worker claimed since the file began
	Skipped int       `json:"skipped"` // jobs waiting now that this worker leaves alone
}

func loadSeen(path string) map[string]*seen {
	out := map[string]*seen{}
	if raw, err := os.ReadFile(path); path != "" && err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (w *worker) noteSeen(repo, workflow string, taken bool, now time.Time) {
	key := strings.ToLower(repo) + " " + workflow
	s := w.received[key]
	if s == nil {
		s = &seen{}
		w.received[key] = s
	}
	s.Last = now
	if taken {
		s.Taken++
	}
}

// keepReceived writes the counters for the local dashboard.
func (w *worker) keepReceived() {
	if w.receivedFile == "" {
		return
	}
	raw, _ := json.MarshalIndent(w.received, "", "  ")
	if err := os.MkdirAll(filepath.Dir(w.receivedFile), 0o755); err == nil {
		_ = atomicfile.Write(w.receivedFile, raw, 0o644)
	}
}
