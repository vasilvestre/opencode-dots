package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"opencode-dots/internal/atomicfile"
)

var contextNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,39}$`)

// contextInfo names the server the page is on, so a person with several servers never mistakes one
// for another (ADR 0029): GET /api/context. DOTS_CONTEXT_NAME is the label, DOTS_CONTEXT_KIND is
// personal, company or client (personal when unset or unknown). It is 404 with no name or an
// unusable one, and the page looks as it always did. The name and kind are not secret: the page
// shows them to a visitor who has not signed in too.
func (d *dash) contextInfo(w http.ResponseWriter, r *http.Request) {
	name := os.Getenv("DOTS_CONTEXT_NAME")
	if !contextNameRE.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	kind := os.Getenv("DOTS_CONTEXT_KIND")
	switch kind {
	case "personal", "company", "client":
	default:
		kind = "personal"
	}
	writeJSON(w, map[string]string{"name": name, "kind": kind, "checkout": d.checkoutCommit(), "build": buildRevision()})
}

// featuresInfo tells the page which optional parts of the dot are switched on (docs/team.md):
// GET /api/features. Always 200; it carries only booleans, so a visitor may read it too.
func (d *dash) featuresInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]bool{"team": d.team})
}

// checkoutCommit is the commit of the repository this dashboard runs from: the prompts and workflows
// it serves. Empty when the folder is not a git checkout.
func (d *dash) checkoutCommit() string {
	out, err := exec.Command("git", "-C", d.root, "describe", "--tags", "--always", "--dirty").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// buildRevision is the commit this binary was compiled from, with a "+" when the tree had edits. It
// can differ from the checkout: push.sh ships a binary built on another machine.
// version is stamped at build time (-ldflags "-X main.version=..."): git describe, so a tag reads v0.1.0.
var version string

func buildRevision() string {
	if version != "" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, dirty := "", ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "+"
			}
		}
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if rev == "" {
		return ""
	}
	return rev + dirty
}

type peer struct {
	Label string `json:"label"`
	Name  string `json:"name,omitempty"`
	Kind  string `json:"kind,omitempty"`
	// Checkout and Build are the commits the peer runs from and was built from.
	Checkout string `json:"checkout,omitempty"`
	Build    string `json:"build,omitempty"`
	Up       bool   `json:"up"`
	// Summary is the last counts the peer answered. Checked is when they were read: a peer
	// that is down keeps its last ones, so the page can say how stale they are.
	Summary *peerSummary `json:"summary,omitempty"`
	Checked string       `json:"checked,omitempty"`
}

// peerSummary is what one server counts about its work, and never what it holds: no
// repository, no pull request, no log line (ADR 0029, case C1). Only numbers are kept from
// a peer's /api/home, /api/autonomy and its own awf or queue through /awf/ or /queue/.
// Failed is a lower bound when the peer's history was cut at its limit (FailedCapped).
type peerSummary struct {
	Runs7d       int  `json:"runs7d"`
	Running      int  `json:"running"`
	Failed       int  `json:"failed"`
	FailedCapped bool `json:"failedCapped,omitempty"`
	Notes        int  `json:"notes"`
	Waiting      int  `json:"waiting"`
	Comments     int  `json:"comments"`
	Problems     int  `json:"problems"`
}

// peersInfo lists the other dots this one can see (DOTS_EXECUTOR_DASHBOARDS: the tunnels to their
// dashboards): GET /api/peers. For each it asks /api/context, with a short timeout, and reports
// name, kind, its counts and whether it answered. Nothing but those is read from a peer.
func (d *dash) peersInfo(w http.ResponseWriter, _ *http.Request) {
	labels := make([]string, 0, len(d.execDash))
	for l := range d.execDash {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	out := make([]peer, len(labels))
	var wg sync.WaitGroup
	client := &http.Client{Timeout: 2 * time.Second}
	for i, l := range labels {
		out[i] = peer{Label: l}
		wg.Add(1)
		go func() {
			defer wg.Done()
			var summary *peerSummary
			var checked string
			numbers := make(chan struct{})
			go func() {
				defer close(numbers)
				summary, checked = d.peerNumbers(l)
			}()
			resp, err := client.Get(d.execDash[l] + "/api/context")
			if err == nil {
				defer resp.Body.Close()
				var c struct{ Name, Kind, Checkout, Build string }
				if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&c) == nil {
					out[i].Name, out[i].Kind, out[i].Checkout, out[i].Build = c.Name, c.Kind, c.Checkout, c.Build
				}
				out[i].Up = true
			}
			<-numbers
			out[i].Summary, out[i].Checked = summary, checked
		}()
	}
	wg.Wait()
	writeJSON(w, out)
}

// peerNumbers reads the counts of one peer and keeps them on disk, so a peer that is down
// still shows the counts it last answered. A partial answer keeps the failed count it last
// read instead of reporting zero, and drops Running because that is a live gauge. Checked is
// when those counts were read.
func (d *dash) peerNumbers(label string) (*peerSummary, string) {
	file := filepath.Join(d.state, "contexts", label+".json")
	var disk peerSummaryFile
	loadJSON(file, &disk)
	s, checked, history := fetchPeerSummary(label, d.execDash[label])
	if s == nil {
		if disk.Checked == "" {
			return nil, ""
		}
		disk.Summary.Running = 0
		return &disk.Summary, disk.Checked
	}
	if !history {
		// No history answered: its zero would erase the last failures this peer had.
		if disk.Checked == "" {
			return s, checked
		}
		s.Failed, s.FailedCapped = disk.Summary.Failed, disk.Summary.FailedCapped
		return s, disk.Checked
	}
	if b, err := json.Marshal(peerSummaryFile{Summary: *s, Checked: checked}); err == nil {
		if os.MkdirAll(filepath.Dir(file), 0o755) == nil {
			_ = atomicfile.Write(file, b, 0o644)
		}
	}
	return s, checked
}

// fetchPeerSummary asks a peer's own dashboard for its counts: the rows of /api/home, the
// gate files of /api/autonomy and the running and recently failed runs of its own awf (/awf/)
// or queue (/queue/), the same proxies its Activity page uses. The dashboard's own answers are
// required; the run sources answer the same shape and either may be missing, so a stopped awf
// or a server with no queue never hides the counts its dashboard gave. It sends no token and
// keeps only numbers, so a peer this machine may not read answers 401 and adds nothing. All
// calls share one deadline. The last result says whether a history answered: only then is the
// failed count complete, because a live execution source carries no finished run.
func fetchPeerSummary(label, dashboard string) (*peerSummary, string, bool) {
	if dashboard == "" || !contextNameRE.MatchString(label) {
		return nil, "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client := &http.Client{}
	get := func(path string, out any) bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dashboard+path, nil)
		if err != nil {
			return false
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out) == nil
	}
	var home []struct{ Runs7d, Notes int }
	var gate struct {
		Held []struct{ Action string }
	}
	if !get("/api/home", &home) || !get("/api/autonomy", &gate) {
		return nil, "", false
	}
	// A server keeps its runs in its own awf, or in its queue when its repositories run on
	// workers. Both answer executions and history in the same shape; neither gates the counts
	// the peer's dashboard answered.
	type runs struct {
		Body struct {
			Executions []struct{ Status string } `json:"executions"`
			Entries    []struct {
				Status    string `json:"status"`
				StartedAt string `json:"started_at"`
			} `json:"entries"`
		} `json:"body"`
	}
	var sources []runs
	capped, sawHistory := false, false
	for _, base := range []string{"/awf", "/queue"} {
		var execs, history runs
		if get(base+"/api/executions", &execs) {
			sources = append(sources, execs)
		}
		if get(base+"/api/history?limit=500", &history) {
			sources = append(sources, history)
			// The queue answers 200 with an empty list when it holds no finished run, so
			// an empty queue history must not stand in for a failed awf history.
			if base == "/awf" || len(history.Body.Entries) > 0 {
				sawHistory = true
			}
			if len(history.Body.Entries) >= 500 {
				capped = true
			}
		}
	}
	s := peerSummary{FailedCapped: capped}
	for _, r := range home {
		s.Runs7d += r.Runs7d
		s.Notes += r.Notes
	}
	since := time.Now().Add(-homeWindow)
	for _, src := range sources {
		for _, e := range src.Body.Executions {
			if strings.EqualFold(e.Status, "running") {
				s.Running++
			}
		}
		for _, e := range src.Body.Entries {
			at, err := time.Parse(time.RFC3339Nano, e.StartedAt)
			if err == nil && at.After(since) && strings.EqualFold(e.Status, "failed") {
				s.Failed++
			}
		}
	}
	for _, h := range gate.Held {
		switch h.Action {
		case "comment", "reply":
			s.Comments++
		case "file-issue":
			s.Problems++
		default:
			s.Waiting++
		}
	}
	return &s, time.Now().UTC().Format(time.RFC3339), sawHistory
}

// peerSummaryFile is what state/contexts/<name>.json keeps for one peer.
type peerSummaryFile struct {
	Summary peerSummary `json:"summary"`
	Checked string      `json:"checked"`
}
