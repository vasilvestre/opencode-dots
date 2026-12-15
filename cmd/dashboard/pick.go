package main

// What a launch can point at: the open issues, the open pull requests and the Jira tickets of a
// repository, in one list. The launcher (ui/launch.js) shows it and fills the run dialog with the
// line the operator picks; nothing here starts a run.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"opencode-dots/internal/repos"
	"opencode-dots/internal/store"
)

// pickTarget is one line of the list: a ticket key, an issue or a pull request.
type pickTarget struct {
	Kind  string `json:"kind"` // ticket, issue or pr
	Ref   string `json:"ref"`  // ABC-11, #27
	Num   int    `json:"num,omitempty"`
	Title string `json:"title"`
}

var pickRepo = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

func (d *dash) pick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONStatus(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET only"})
		return
	}
	repo := r.URL.Query().Get("repo")
	if !pickRepo.MatchString(repo) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "repo is owner/name"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	tickets := d.jiraTickets(ctx, repo)
	var (
		wg            sync.WaitGroup
		mu            sync.Mutex
		notes         []string
		issues, pulls []pickTarget
	)
	collect := func(kind string, into *[]pickTarget) {
		defer wg.Done()
		items, err := d.ghOpen(ctx, repo, kind)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			notes = append(notes, kind+": "+err.Error())
			return
		}
		*into = items
	}
	wg.Add(2)
	go collect("issue", &issues)
	go collect("pr", &pulls)
	wg.Wait()

	targets := append(tickets, issues...)
	targets = append(targets, pulls...)
	writeJSON(w, map[string]any{"repo": repo, "targets": targets, "notes": notes, "defaults": d.runDefaults(repo)})
}

// runDefaults are the key=value fields tend.list holds for one repository: the inputs a run started by
// hand must carry, the autonomy ceiling and the verify block among them. bin/run replays them itself; the
// launcher posts straight to awf, so it reads them here instead.
func (d *dash) runDefaults(repo string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(filepath.Join(d.root, "tend.list"))
	if err != nil {
		return out
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != repo {
			continue
		}
		for _, field := range fields[2:] {
			key, value, ok := strings.Cut(field, "=")
			if ok && value != "" {
				out[key] = value
			}
		}
		return out
	}
	return out
}

// ghOpen lists the open issues or pull requests of a repository. The dashboard runs as the owner,
// so gh already holds the token it needs.
func (d *dash) ghOpen(ctx context.Context, repo, kind string) ([]pickTarget, error) {
	out, err := exec.CommandContext(ctx, d.ghBin(), kind, "list", "--repo", repo, "--state", "open",
		"--limit", "50", "--json", "number,title").Output()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	targets := make([]pickTarget, 0, len(rows))
	for _, row := range rows {
		targets = append(targets, pickTarget{Kind: kind, Ref: "#" + strconv.Itoa(row.Number), Num: row.Number, Title: row.Title})
	}
	return targets, nil
}

// jiraTickets lists the tickets bin/jira-poll recorded for the projects this repository maps to in
// repos.yaml. A repository with no tracker, or a project not polled yet, gives an empty list.
func (d *dash) jiraTickets(ctx context.Context, repo string) []pickTarget {
	projects := d.repoProjects(repo)
	if len(projects) == 0 {
		return nil
	}
	st, err := store.Open(filepath.Join(d.state, "dots.db"))
	if err != nil {
		return nil
	}
	defer st.Close()
	var targets []pickTarget
	for _, project := range projects {
		tickets, err := st.Tickets(ctx, project, 50)
		if err != nil {
			continue
		}
		for _, tk := range tickets {
			ref := tk.Ref
			if i := strings.IndexByte(ref, ':'); i >= 0 {
				ref = ref[i+1:]
			}
			targets = append(targets, pickTarget{Kind: "ticket", Ref: ref, Title: tk.Title})
		}
	}
	return targets
}

// repoProjects is the tracker projects of one repository, read from the same repos.yaml the Repos
// page edits.
func (d *dash) repoProjects(repo string) []string {
	data, err := os.ReadFile(d.reposConfigPath())
	if err != nil {
		return nil
	}
	doc, err := repos.Parse(data)
	if err != nil {
		return nil
	}
	resolved, err := repos.Resolve(doc)
	if err != nil {
		return nil
	}
	for i, entry := range doc.Repos {
		if entry.Name != repo {
			continue
		}
		var out []string
		for _, p := range projectsValue(resolved[i], "jira") {
			if projectKey.MatchString(p) {
				out = append(out, p)
			}
		}
		return out
	}
	return nil
}

var projectKey = regexp.MustCompile(`^[A-Z][A-Z0-9]+$`)
