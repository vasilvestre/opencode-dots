// Package jobs is the queue between a server that watches GitHub and the workers that run the
// work (ADR 0031, ADR 0042). The watcher posts a run the way it posts to awf; the queue keeps it
// until a worker claims it, so a worker that is off delays a job and never loses it. A claim is a
// lease the worker renews with a heartbeat: a worker that disappears gives the job back, and one
// that stops releases it (ADR 0064).
package jobs

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"opencode-dots/internal/atomicfile"
)

type State string

const (
	Pending   State = "pending"
	Taken     State = "taken"
	Done      State = "done"
	Failed    State = "failed"
	Cancelled State = "cancelled"
	Expired   State = "expired"
)

var (
	ErrNotFound  = errors.New("jobs: no such job")
	ErrTaken     = errors.New("jobs: already taken by another worker")
	ErrForbidden = errors.New("jobs: not a repository of this worker")
	ErrPaused    = errors.New("jobs: this repository is stopped (an emergency stop)")
	ErrAgent     = errors.New("jobs: this worker does not run the agent the job needs")
	ErrNotYours  = errors.New("jobs: this job is held by another worker")
	ErrAssignee  = errors.New("jobs: this job is assigned to another login")
)

// MaxAttempts is how many expired leases a job may leave before the queue gives up on it (ADR 0064,
// ADR 0079): a worker that stops releases its job politely and that does not count, so a reboot never
// burns an attempt. A lease that runs out still counts, so a job that kills its worker cannot loop.
const MaxAttempts = 3

// Job is one run to do.
type Job struct {
	ID        string         `json:"id"`
	Repo      string         `json:"repo"` // lower-cased owner/name, from the run's `repo` input
	Scope     string         `json:"scope"`
	Workflow  string         `json:"workflow"`
	Inputs    map[string]any `json:"inputs"`
	Created   time.Time      `json:"created"`
	State     State          `json:"state"`
	Attempts  int            `json:"attempts,omitempty"` // how many times it was claimed
	By        string         `json:"by,omitempty"`
	Assignee  string         `json:"assignee,omitempty"`  // login whose worker may claim; empty: any listed worker
	Assignees []string       `json:"assignees,omitempty"` // when several logins may claim
	Lease     time.Time      `json:"lease,omitzero"`      // a taken job whose lease has passed is claimable again
	Finished  time.Time      `json:"finished,omitzero"`
	Note      string         `json:"note,omitempty"`
	Cost      float64        `json:"cost_usd,omitempty"` // what the run spent, reported by the worker
}

// Queue holds the jobs, in memory and in a private file.
type Queue struct {
	mu   sync.Mutex
	path string
	Now  func() time.Time
	// Lease is how long a claim lives without a heartbeat. PendingTTL is how long an unclaimed job
	// waits before it expires (a worker that comes back after days must not run stale work).
	Lease, PendingTTL, Keep time.Duration
	jobs                    map[string]*Job
	stateDir                string // where an emergency stop (bin/pause) leaves its files
}

// Open loads the queue from stateDir (empty: memory only). A missing or unreadable file starts empty.
func Open(stateDir string) *Queue {
	q := &Queue{Now: time.Now, Lease: 2 * time.Minute, PendingTTL: 24 * time.Hour, Keep: 7 * 24 * time.Hour, jobs: map[string]*Job{}}
	q.stateDir = stateDir
	if stateDir == "" {
		return q
	}
	q.path = filepath.Join(stateDir, "jobs.json")
	q.load()
	return q
}

// load reads the file once. One that is missing, unreadable, corrupted or readable by others
// leaves the queue empty.
func (q *Queue) load() {
	info, err := os.Stat(q.path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&^0o600 != 0 {
		return
	}
	raw, err := os.ReadFile(q.path)
	if err != nil {
		return
	}
	var f struct {
		Jobs map[string]*Job `json:"jobs"`
	}
	if json.Unmarshal(raw, &f) == nil && f.Jobs != nil {
		q.jobs = f.Jobs
	}
}

// find is the job with that id. The caller holds q.mu.
func (q *Queue) find(id string) (*Job, error) {
	j, ok := q.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return j, nil
}

// held is the job when by holds it in one of these states. The caller holds q.mu.
func (q *Queue) held(id, by string, states ...State) (*Job, error) {
	j, err := q.find(id)
	if err != nil {
		return nil, err
	}
	if j.By != by {
		return nil, ErrNotYours
	}
	if slices.Contains(states, j.State) {
		return j, nil
	}
	return nil, ErrNotYours
}

func (q *Queue) save() {
	if q.path == "" {
		return
	}
	raw, err := json.MarshalIndent(map[string]any{"version": 1, "jobs": q.jobs}, "", "  ")
	if err != nil {
		return
	}
	_ = atomicfile.Write(q.path, raw, 0o600) // the queue is rewritten on the next change
}

// settle moves what time has overtaken: an old pending job expires, a lease that ran out at the cap
// gives up, an old finished one goes. The caller holds q.mu.
func (q *Queue) settle() {
	now := q.Now()
	for id, j := range q.jobs {
		switch {
		case j.State == Pending && now.Sub(j.Created) > q.PendingTTL:
			j.State, j.Finished, j.Note = Expired, now, "no worker took it in time"
		case q.claimable(j) && j.Attempts >= MaxAttempts:
			j.State, j.By, j.Lease, j.Finished = Failed, "", time.Time{}, now
			j.Note = fmt.Sprintf("gave up after %d attempts", MaxAttempts)
		case j.State != Pending && j.State != Taken && now.Sub(j.Finished) > q.Keep:
			delete(q.jobs, id)
		}
	}
}

// Enqueue stores a run. The repository comes from the `repo` input: a run without one cannot be
// scoped to a worker, so it is refused. assignees, when given, are the logins whose workers may
// claim the job; none keeps the unassigned rule.
func (q *Queue) Enqueue(scope, workflow string, inputs map[string]any, assignees ...string) (Job, error) {
	repo, _ := inputs["repo"].(string)
	repo = strings.ToLower(strings.TrimSpace(repo))
	if !strings.Contains(repo, "/") || scope == "" || workflow == "" {
		return Job{}, errors.New("jobs: a run needs a scope, a workflow and a repo input")
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return Job{}, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.settle()
	// The same work already waiting or running is not a second job: a watcher that retries after a
	// timeout, or a person who posts twice, must not start two workers on one item.
	key, _ := json.Marshal(inputs)
	for _, old := range q.jobs {
		if old.State != Pending && old.State != Taken {
			continue
		}
		if old.Scope != scope || old.Workflow != workflow {
			continue
		}
		if have, _ := json.Marshal(old.Inputs); bytes.Equal(have, key) {
			return *old, nil
		}
	}
	j := &Job{ID: "job-" + hex.EncodeToString(raw), Repo: repo, Scope: scope, Workflow: workflow, Inputs: inputs, Created: q.Now(), State: Pending}
	for _, login := range assignees {
		login = strings.TrimSpace(login)
		if login == "" || slices.ContainsFunc(j.Assignees, func(s string) bool { return strings.EqualFold(s, login) }) {
			continue
		}
		j.Assignees = append(j.Assignees, login)
	}
	if len(j.Assignees) == 1 {
		j.Assignee = j.Assignees[0]
	}
	q.jobs[j.ID] = j
	q.save()
	return *j, nil
}

// paused says whether the whole dot or this repository is under an emergency stop (bin/pause): its
// jobs are not offered or claimed, and a claim held on one is cancelled at its next renewal.
func (q *Queue) paused(repo string) bool {
	if q.stateDir == "" {
		return false
	}
	for _, name := range []string{"all", strings.ReplaceAll(repo, "/", "__")} {
		if _, err := os.Stat(filepath.Join(q.stateDir, "pause", name+".json")); err == nil {
			return true
		}
	}
	return false
}

func (q *Queue) claimable(j *Job) bool {
	return j.State == Pending || (j.State == Taken && !q.Now().Before(j.Lease))
}

// needs is the agent CLI a job runs on: its `provider` input, opencode when it names none (the
// workflows default to it), and "" for "any", which the worker fills with the agent it has.
func needs(j *Job) string {
	switch p, _ := j.Inputs["provider"].(string); p {
	case "":
		return "opencode"
	case "any":
		return ""
	default:
		return p
	}
}

// runnable says whether a worker declaring these agents can run the job. A worker that declares
// none is an older one, or one that says nothing: it is not filtered.
func runnable(j *Job, agents []string) bool {
	return len(agents) == 0 || needs(j) == "" || slices.Contains(agents, needs(j))
}

// assigned says whether login may claim j. No assignee allows every listed worker.
func assigned(j *Job, login string) bool {
	if j.Assignee == "" && len(j.Assignees) == 0 {
		return true
	}
	matches := func(want string) bool { return strings.EqualFold(want, login) }
	if j.Assignee != "" && matches(j.Assignee) {
		return true
	}
	return slices.ContainsFunc(j.Assignees, matches)
}

// Pending lists the jobs a worker may claim now, oldest first, for the repositories it may serve
// and the agents it runs (none given: every agent). It hides jobs assigned to another login.
func (q *Queue) Pending(repos map[string]bool, agents ...string) []Job {
	return q.PendingFor("", repos, agents...)
}

// PendingFor is Pending for one worker login: it also hides jobs assigned to
// another login.
func (q *Queue) PendingFor(login string, repos map[string]bool, agents ...string) []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.settle()
	var out []Job
	for _, j := range q.jobs {
		if repos[j.Repo] && q.claimable(j) && !q.paused(j.Repo) && runnable(j, agents) && assigned(j, login) {
			out = append(out, *j)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Created.Before(out[b].Created) })
	return out
}

// Claim gives the job to by, if it is still free and one of the worker's repositories. The first
// claim wins; a claim whose lease ran out can be taken over. The holder claiming again renews its
// lease (the heartbeat) and gets the job back, whose State is Cancelled when the watcher cancelled
// the run: the worker must then stop it. A job handed out MaxAttempts times ends failed instead and
// the claim that finds it so gets ErrTaken (ADR 0064).
func (q *Queue) Claim(id, by string, repos map[string]bool, agents ...string) (Job, error) {
	return q.ClaimAs(id, by, by, repos, agents...)
}

// ClaimAs is Claim for a worker token whose login is separate from the holder
// name: a job assigned to another login answers ErrAssignee.
func (q *Queue) ClaimAs(id, by, login string, repos map[string]bool, agents ...string) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.settle()
	j, err := q.find(id)
	if err != nil {
		return Job{}, err
	}
	if !repos[j.Repo] {
		return Job{}, ErrForbidden
	}
	if !assigned(j, login) {
		return Job{}, ErrAssignee
	}
	if j.By != by && !runnable(j, agents) {
		return Job{}, ErrAgent // a holder renewing its claim has already shown it can run it
	}
	switch {
	case j.By == by && j.State == Cancelled:
		return *j, nil // the stop signal; nothing to renew
	case q.paused(j.Repo) && j.By == by && j.State == Taken:
		j.State, j.Finished, j.Note = Cancelled, q.Now(), "stopped by an emergency stop"
		q.save()
		return *j, nil // the worker sees Cancelled and stops its run
	case q.paused(j.Repo):
		return Job{}, ErrPaused
	case j.By == by && j.State == Taken:
		j.Lease, j.Note = q.Now().Add(q.Lease), ""
		q.save()
		return *j, nil
	case q.claimable(j):
		j.State, j.By, j.Lease, j.Note = Taken, by, q.Now().Add(q.Lease), ""
		j.Attempts++
		q.save()
		return *j, nil
	}
	return Job{}, ErrTaken
}

// Release gives back a job by holds without finishing it: it returns to pending, without owner or
// lease, and the next claim starts it again (ADR 0064). A worker that stops uses it, so a restart
// costs a second run and not a lost job. Like Claim, it is refused for a repository the worker does
// not serve, and the job's age restarts so the pending expiry does not count the run that was cut.
// The price of the run that was cut is kept, so it still counts when the job ends later.
// A polite release does not count as an attempt (ADR 0079): the claim incremented Attempts, so it
// goes back down here. Release does not call settle first, because a long run whose lease expired
// on its last allowed claim must still be able to give the job back instead of being failed.
func (q *Queue) Release(id, by string, repos map[string]bool, cost ...float64) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, err := q.held(id, by, Taken)
	if err != nil {
		return Job{}, err
	}
	if !repos[j.Repo] {
		return Job{}, ErrForbidden
	}
	for _, c := range cost {
		if c > 0 {
			j.Cost += c
		}
	}
	if j.Attempts > 0 {
		j.Attempts--
	}
	j.State, j.By, j.Lease, j.Note, j.Created = Pending, "", time.Time{}, "", q.Now()
	q.save()
	return *j, nil
}

// Finish records the end of a claimed job: status is done or failed.
func (q *Queue) Finish(id, by string, status State, note string, cost float64) (Job, error) {
	if status != Done && status != Failed {
		return Job{}, errors.New("jobs: a job finishes as done or failed")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	j, err := q.held(id, by, Taken, Cancelled)
	if err != nil {
		return Job{}, err
	}
	if j.State == Taken {
		j.State = status
	}
	j.Finished, j.Note = q.Now(), note
	if cost > 0 {
		j.Cost += cost
	}
	q.save()
	return *j, nil
}

// Cancel stops a job: a pending one never runs, a taken one tells its worker at the next heartbeat.
func (q *Queue) Cancel(id string) (Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.jobs[id]
	if !ok || (j.State != Pending && j.State != Taken) {
		return Job{}, false
	}
	j.State, j.Finished, j.Note = Cancelled, q.Now(), "cancelled by the watcher"
	q.save()
	return *j, true
}

// All lists every job, newest first, for the owner's view.
func (q *Queue) All() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.settle()
	out := make([]Job, 0, len(q.jobs))
	for _, j := range q.jobs {
		out = append(out, *j)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Created.After(out[b].Created) })
	return out
}
