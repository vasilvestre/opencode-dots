package main

import (
	"net/http"
	"os"
	"regexp"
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
