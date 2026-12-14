package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"
)

// The Repos view shows what this machine holds and what the instances it reaches hold (ADR 0076):
// the local repos.yaml, the repositories this machine's worker serves, and the ones each instance
// of settings.executors watches. A remote row is read-only: a switch writes this machine's
// repos.yaml alone (ADR 0004), and this dashboard never writes to another one.

const remoteReposTimeout = 2 * time.Second

// instanceState is what the page shows of one instance: its name, its dashboard and whether it
// answered. An instance that did not answer keeps its rows out and is named unreachable.
type instanceState struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
	Up   bool   `json:"up"`
}

// instanceRepos is one instance's answer, before it is merged into the rows.
type instanceRepos struct {
	instanceState
	Names []string
	Rows  map[string]repoRow
}

// readInstance asks one dashboard for the repository names it watches, then for its rows. Both
// calls share one deadline, so an instance costs the page about two seconds at most; there is no
// retry. The caller's cookie travels with the request: the remote decides what it answers to them.
func readInstance(name, base string, r *http.Request) instanceRepos {
	inst := instanceRepos{instanceState: instanceState{Name: name, URL: base}}
	ctx, cancel := context.WithTimeout(context.Background(), remoteReposTimeout)
	defer cancel()
	get := func(path string, v any) bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return false
		}
		if r != nil {
			if c := r.Header.Get("Cookie"); c != "" {
				req.Header.Set("Cookie", c)
			}
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v) == nil
	}
	var names []string
	if !get("/api/repos/names", &names) {
		return inst
	}
	inst.Up = true
	for _, n := range names {
		if repoNameRE.MatchString(n) {
			inst.Names = append(inst.Names, n)
		}
	}
	// The features are optional: a remote that refuses its config to this caller still shows a name.
	var cfg reposConfig
	if get("/api/repos/config", &cfg) {
		inst.Rows = make(map[string]repoRow, len(cfg.Repos))
		for _, row := range cfg.Repos {
			inst.Rows[row.Name] = row
		}
	}
	return inst
}

// mergeInstances adds the worker's repositories and each reachable instance's to cfg, and writes
// every origin on its row. A row this machine holds keeps its own features: that is the only one a
// switch can change, and the row a remote adds takes the features that remote answered.
func (d *dash) mergeInstances(cfg *reposConfig, r *http.Request) {
	cfg.Instances = []instanceState{}
	at := make(map[string]int, len(cfg.Repos))
	for i := range cfg.Repos {
		cfg.Repos[i].Origins = []string{"local"}
		at[cfg.Repos[i].Name] = i
	}
	mark := func(repo, origin string, from *repoRow) {
		if i, ok := at[repo]; ok {
			if !slices.Contains(cfg.Repos[i].Origins, origin) {
				cfg.Repos[i].Origins = append(cfg.Repos[i].Origins, origin)
			}
			return
		}
		next := repoRow{Name: repo, Features: map[string]featureState{}, Provider: "opencode", RunsOn: "server"}
		if from != nil {
			next = *from
			if next.Features == nil {
				next.Features = map[string]featureState{}
			}
		}
		// The page reads every switch of a row, so a row without a block still needs its shape.
		for _, key := range toggles {
			if _, ok := next.Features[key]; !ok {
				next.Features[key] = featureState{}
			}
		}
		next.Origins = []string{origin}
		at[repo] = len(cfg.Repos)
		cfg.Repos = append(cfg.Repos, next)
	}
	for _, repo := range d.servedRepos() {
		mark(repo, "worker", nil)
	}
	addrs := d.executorAddrs()
	names := make([]string, 0, len(addrs))
	for name := range addrs {
		if d.execDash[name] != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	answers := make([]instanceRepos, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers[i] = readInstance(name, d.execDash[name], r)
		}()
	}
	wg.Wait()
	for _, inst := range answers {
		cfg.Instances = append(cfg.Instances, inst.instanceState)
		if !inst.Up {
			continue
		}
		for _, repo := range inst.Names {
			if row, ok := inst.Rows[repo]; ok {
				mark(repo, inst.Name, &row)
			} else {
				mark(repo, inst.Name, nil)
			}
		}
	}
}
