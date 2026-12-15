package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"opencode-dots/internal/events"
	"opencode-dots/internal/jobs"
	"opencode-dots/internal/repos"
	"opencode-dots/internal/workertokens"
)

// The queue (internal/jobs) is an awf look-alike for a watcher: awf-gh posts a run to
// {awf_url}/api/workflows/{scope}/{workflow}/run and may cancel it with DELETE
// {awf_url}/api/executions/{id}. With awf_url set to the dashboard's /queue the run is kept until a
// worker claims it (worker listener, jobs routes below). Mercure only wakes a worker up: the
// queue is the truth, and a worker polls it too, so a missed message delays a job and loses none.

// publish tells the hub that something happened to a job, on the repository's private topic.
// Best effort and in the background: the queue does not depend on it.
func (d *dash) publish(j jobs.Job, kind, by, status string) {
	if d.hub == nil || d.hub.publisher == nil {
		return
	}
	payload, _ := json.Marshal(map[string]string{"kind": kind, "job": j.ID, "repo": j.Repo, "workflow": j.Workflow, "by": by, "status": status})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := d.hub.publisher.Publish(ctx, events.RepoTopic(j.Repo), payload, true); err != nil {
			log.Printf("hub: could not publish a %s event: %v", kind, err)
		}
	}()
}

// queueRun accepts a run the way awf does: 202 and an execution id, here the job id.
func (d *dash) queueRun(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/queue/api/workflows/"), "/")
	parts := strings.Split(rest, "/")
	if r.Method != http.MethodPost || len(parts) != 3 || parts[2] != "run" {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Inputs map[string]any `json:"inputs"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil || in.Inputs == nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]string{"error": "inputs are required"})
		return
	}
	inputs := in.Inputs
	assignees, err := d.resolveAssignment(inputs)
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	j, err := d.queue.Enqueue(parts[0], parts[1], inputs, assignees...)
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	d.publish(j, "job", "", "pending")
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"body": map[string]string{"execution_id": j.ID}})
}

// resolveAssignment reads a `for` input, or the repository's logins from repos.yaml, and
// lowers the job's autonomy input to the tightest ceiling of those logins. It removes `for`
// from inputs: the workflow must never see it.
func (d *dash) resolveAssignment(inputs map[string]any) ([]string, error) {
	explicit := ""
	if v, ok := inputs["for"]; ok {
		delete(inputs, "for")
		s, _ := v.(string)
		explicit = strings.TrimSpace(s)
		if !repos.ValidLogin(explicit) {
			return nil, errors.New("for must be a GitHub login")
		}
	}
	var assignees []string
	if explicit != "" {
		assignees = []string{explicit}
	} else if repo, _ := inputs["repo"].(string); repo != "" {
		list, err := repos.AssignedLogins(filepath.Join(d.root, "repos.yaml"), repo)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		assignees = list
	}
	if len(assignees) > 0 && d.wtokens != nil {
		ceiling := ""
		for _, login := range assignees {
			ceiling = workertokens.ClampAutonomy(ceiling, d.wtokens.Ceiling(login))
		}
		if ceiling != "" {
			current, _ := inputs["autonomy"].(string)
			inputs["autonomy"] = workertokens.ClampAutonomy(current, ceiling)
		}
	}
	return assignees, nil
}

// queueAssignees tells bin/run whether a repository's manual run belongs in the queue: the
// logins whose workers may claim it, from repos.yaml.
func (d *dash) queueAssignees(w http.ResponseWriter, r *http.Request) {
	logins, err := repos.AssignedLogins(filepath.Join(d.root, "repos.yaml"), r.URL.Query().Get("repo"))
	if err != nil && !os.IsNotExist(err) {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	if logins == nil {
		logins = []string{}
	}
	writeJSON(w, map[string]any{"assignees": logins})
}

// queueExecution is GET or DELETE /queue/api/executions/{id}: GET answers like awf, so
// bin/run --follow can watch a queued job; DELETE is 204 whether or not the job is known.
func (d *dash) queueExecution(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/queue/api/executions/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		j, ok := d.queuedJob(id)
		if !ok {
			writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "no such job"})
			return
		}
		writeJSON(w, map[string]any{"body": map[string]any{"execution_id": j.ID, "workflow_name": j.Workflow, "status": awfStatus(j.State), "target": jobTarget(j), "worker": j.By}})
	case http.MethodDelete:
		if j, ok := d.queue.Cancel(id); ok {
			d.publish(j, "cancelled", j.By, "cancelled")
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// queueList is the owner's view of every job.
func (d *dash) queueList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"jobs": d.queue.All()})
}

// workerAuth resolves the bearer token of a worker and the repositories it may serve.
func (d *dash) workerAuth(w http.ResponseWriter, r *http.Request) (workertokens.Token, map[string]bool, bool) {
	t, ok := d.wtokens.Lookup(bearer(r))
	if !ok {
		time.Sleep(d.wtokens.FailDelay)
		writeJSONStatus(w, http.StatusUnauthorized, map[string]string{"error": "invalid or revoked worker token"})
		return workertokens.Token{}, nil, false
	}
	set := map[string]bool{}
	for _, repo := range d.workerRepos(t) {
		set[strings.ToLower(repo)] = true
	}
	return t, set, true
}

// workerName is who holds a claim: the token's label and this process's instance id, so two
// machines sharing one token are two holders and never renew each other's claim.
func workerName(t workertokens.Token, r *http.Request) string {
	inst := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
			return c
		}
		return -1
	}, strings.ToLower(r.Header.Get("X-Worker-Instance")))
	if len(inst) > 32 {
		inst = inst[:32]
	}
	return t.Label + "#" + inst
}

// workerAgents are the agent CLIs a worker says it runs, from its X-Worker-Agents header
// ("claude,opencode"). None means it says nothing and is not filtered.
func workerAgents(r *http.Request) []string {
	var out []string
	for a := range strings.SplitSeq(strings.ToLower(r.Header.Get("X-Worker-Agents")), ",") {
		if a = strings.TrimSpace(a); a == "claude" || a == "opencode" {
			out = append(out, a)
		}
	}
	return out
}

// pollingWorkers remembers each worker that read the queue: its agents and when it last did. It is
// in memory only, a worker is back within a minute of a restart.
type pollingWorkers struct {
	mu   sync.Mutex
	seen map[string]pollingWorker
}

type pollingWorker struct {
	Name   string    `json:"name"`
	Agents []string  `json:"agents"`
	Seen   time.Time `json:"seen"`
}

func (p *pollingWorkers) note(name string, agents []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seen == nil {
		p.seen = map[string]pollingWorker{}
	}
	p.seen[name] = pollingWorker{Name: name, Agents: agents, Seen: time.Now()}
}

func (p *pollingWorkers) list() []pollingWorker {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]pollingWorker, 0, len(p.seen))
	for _, w := range p.seen {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// queueWorkers is the owner's view of the workers reading the queue.
func (d *dash) queueWorkers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"workers": d.polling.list()})
}

func (d *dash) jobsPending(w http.ResponseWriter, r *http.Request) {
	t, repos, ok := d.workerAuth(w, r)
	if !ok {
		return
	}
	d.polling.note(workerName(t, r), workerAgents(r))
	writeJSON(w, map[string]any{"jobs": d.queue.PendingFor(t.Login, repos, workerAgents(r)...)})
}

func (d *dash) jobClaim(w http.ResponseWriter, r *http.Request) {
	t, repos, ok := d.workerAuth(w, r)
	if !ok {
		return
	}
	j, err := d.queue.ClaimAs(r.PathValue("id"), workerName(t, r), t.Login, repos, workerAgents(r)...)
	if err != nil {
		jobError(w, err)
		return
	}
	d.publish(j, "taken", workerName(t, r), "taken")
	writeJSON(w, j)
}

func (d *dash) jobHeartbeat(w http.ResponseWriter, r *http.Request) {
	t, repos, ok := d.workerAuth(w, r)
	if !ok {
		return
	}
	j, err := d.queue.ClaimAs(r.PathValue("id"), workerName(t, r), t.Login, repos, workerAgents(r)...)
	if err != nil {
		jobError(w, err)
		return
	}
	writeJSON(w, map[string]bool{"cancelled": j.State == jobs.Cancelled})
}

func (d *dash) jobFinish(w http.ResponseWriter, r *http.Request) {
	t, _, ok := d.workerAuth(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string  `json:"status"`
		Note   string  `json:"note"`
		Cost   float64 `json:"cost_usd"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in) != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	j, err := d.queue.Finish(r.PathValue("id"), workerName(t, r), jobs.State(in.Status), in.Note, in.Cost)
	if err != nil {
		jobError(w, err)
		return
	}
	d.publish(j, "finished", workerName(t, r), in.Status)
	writeJSON(w, map[string]string{"status": "ok"})
}

// jobRelease gives a job back when its worker stops: the job returns to pending for the next claim
// (ADR 0064). Same token as the claim it gives back.
func (d *dash) jobRelease(w http.ResponseWriter, r *http.Request) {
	t, repos, ok := d.workerAuth(w, r)
	if !ok {
		return
	}
	var in struct {
		Cost float64 `json:"cost_usd"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	j, err := d.queue.Release(r.PathValue("id"), workerName(t, r), repos, in.Cost)
	if err != nil {
		jobError(w, err)
		return
	}
	d.publish(j, "released", workerName(t, r), string(j.State))
	writeJSON(w, j)
}

func jobError(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, jobs.ErrTaken), errors.Is(err, jobs.ErrNotYours), errors.Is(err, jobs.ErrAssignee):
		code = http.StatusConflict
	case errors.Is(err, jobs.ErrForbidden), errors.Is(err, jobs.ErrAgent):
		code = http.StatusForbidden
	case errors.Is(err, jobs.ErrPaused):
		code = http.StatusLocked
	}
	writeJSONStatus(w, code, map[string]string{"error": err.Error()})
}

// awfStatus maps a job state to the status awf gives an execution, so the Activity view reads a
// queued run like any other.
func awfStatus(s jobs.State) string {
	switch s {
	case jobs.Pending:
		return "pending"
	case jobs.Taken:
		return "running"
	case jobs.Done:
		return "completed"
	case jobs.Failed, jobs.Expired:
		return "failed"
	}
	return string(s)
}

// jobTarget is the repository and pull request or issue a run is about, as the history shows it.
func jobTarget(j jobs.Job) string {
	for _, k := range []string{"pr", "issue"} {
		if n, _ := j.Inputs[k].(string); n != "" {
			return j.Repo + "#" + n
		}
	}
	return j.Repo
}

// queueExecutions answers like awf's /api/executions: the runs still waiting or running.
func (d *dash) queueExecutions(w http.ResponseWriter, r *http.Request) {
	list := []map[string]any{}
	for _, j := range d.queue.All() {
		if j.State == jobs.Pending || j.State == jobs.Taken {
			list = append(list, map[string]any{"execution_id": j.ID, "workflow_name": j.Workflow, "status": awfStatus(j.State),
				"started_at": j.Created.Format(time.RFC3339Nano), "updated_at": j.Created.Format(time.RFC3339Nano), "target": jobTarget(j), "worker": j.By, "replayable": true})
		}
	}
	writeJSON(w, map[string]any{"body": map[string]any{"executions": list}})
}

// queueHistory answers like awf's /api/history: the runs that ended, newest first.
func (d *dash) queueHistory(w http.ResponseWriter, r *http.Request) {
	limit := atoiLimit(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	list := []map[string]any{}
	for _, j := range d.queue.All() {
		if j.State == jobs.Pending || j.State == jobs.Taken {
			continue
		}
		e := map[string]any{"id": j.ID, "execution_id": j.ID, "workflow_name": j.Workflow, "status": awfStatus(j.State),
			"started_at": j.Created.Format(time.RFC3339Nano), "target": jobTarget(j), "worker": j.By, "note": j.Note, "cost": j.Cost, "replayable": true}
		if !j.Finished.IsZero() {
			e["completed_at"] = j.Finished.Format(time.RFC3339Nano)
			e["duration_ms"] = j.Finished.Sub(j.Created).Milliseconds()
		}
		list = append(list, e)
		if len(list) == limit {
			break
		}
	}
	writeJSON(w, map[string]any{"body": map[string]any{"entries": list}})
}

// queueSpend is the finished jobs, which carry the price their worker reported. A server that
// queues nothing has none.
func (d *dash) queueSpend() []jobs.Job {
	if d.queue == nil {
		return nil
	}
	var out []jobs.Job
	for _, j := range d.queue.All() {
		if j.State == jobs.Done || j.State == jobs.Failed {
			out = append(out, j)
		}
	}
	return out
}

// queuedJob is the job with that id, when the queue knows it.
func (d *dash) queuedJob(id string) (jobs.Job, bool) {
	if d.queue == nil || !strings.HasPrefix(id, "job-") {
		return jobs.Job{}, false
	}
	for _, j := range d.queue.All() {
		if j.ID == id {
			return j, true
		}
	}
	return jobs.Job{}, false
}

// jobHints tells a worker where its team keeps the projects of the owners it serves
// (settings.checkout_hints). Only the owners of repositories the token covers: a worker learns nothing
// about the others. A suggestion, never an order.
func (d *dash) jobHints(w http.ResponseWriter, r *http.Request) {
	_, served, ok := d.workerAuth(w, r)
	if !ok {
		return
	}
	hints := map[string]string{}
	if doc, err := repos.Load(filepath.Join(d.root, "repos.yaml")); err == nil {
		for repo := range served {
			owner := repo[:strings.IndexByte(repo, '/')]
			if dir, ok := doc.Settings.CheckoutHint(owner); ok {
				hints[owner] = dir
			}
		}
	}
	writeJSON(w, map[string]any{"hints": hints})
}
