package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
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
	writeJSON(w, map[string]string{"name": name, "kind": kind})
}

type peer struct {
	Label string `json:"label"`
	Name  string `json:"name,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Up    bool   `json:"up"`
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
			var c struct{ Name, Kind string }
			if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&c) == nil {
				out[i].Name, out[i].Kind = c.Name, c.Kind
			}
			out[i].Up = true
		}()
	}
	wg.Wait()
	writeJSON(w, out)
}
