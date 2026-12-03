package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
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
}

// peersInfo lists the other dots this one can see (DOTS_EXECUTOR_DASHBOARDS: the tunnels to their
// dashboards): GET /api/peers. For each it asks /api/context, with a short timeout, and reports
// name, kind and whether it answered. Nothing but those is read from a peer.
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
			resp, err := client.Get(d.execDash[l] + "/api/context")
			if err != nil {
				return
			}
			defer resp.Body.Close()
			var c struct{ Name, Kind, Checkout, Build string }
			if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&c) == nil {
				out[i].Name, out[i].Kind, out[i].Checkout, out[i].Build = c.Name, c.Kind, c.Checkout, c.Build
			}
			out[i].Up = true
		}()
	}
	wg.Wait()
	writeJSON(w, out)
}
