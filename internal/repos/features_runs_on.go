package repos

import "errors"

func init() { Register(runsOn{}) }

// QueueExecutor is the executor `runs_on: workers` uses: the job queue of this server's own dashboard.
const (
	QueueExecutor = "queue"
	queueAddress  = "http://127.0.0.1:8099/queue"
)

// runsOn is the one switch for where a repository's tasks run: `server` (the default: this
// machine's awf) or `workers` (the job queue, any connected worker takes the job with its own
// agent). Resolve turns `workers` into executor: queue and provider: any, so nothing else has
// to be set. It emits nothing itself.
type runsOn struct{ base }

func (runsOn) Key() string { return "runs_on" }
func (runsOn) Doc() string {
	return "where the tasks run: server (default) or workers (the job queue: a connected worker takes each job with its own agent; sets executor and provider for you)"
}

func (runsOn) Check(v any) error {
	if s, ok := v.(string); !ok || (s != "server" && s != "workers") {
		return errors.New("must be server or workers")
	}
	return nil
}

func (runsOn) Emit(*Resolved, *Output) error { return nil }

// expandRunsOn sets the keys a `workers` repository implies, unless it already chose them,
// and makes sure the queue executor exists.
func expandRunsOn(r *Resolved, doc *Document) {
	if r.Values["runs_on"] != "workers" {
		return
	}
	if _, ok := r.Values["executor"]; !ok {
		r.Values["executor"] = QueueExecutor
	}
	if _, ok := r.Values["provider"]; !ok {
		r.Values["provider"] = "any"
	}
	if doc.Settings.Executors == nil {
		doc.Settings.Executors = map[string]string{}
	}
	if _, ok := doc.Settings.Executors[QueueExecutor]; !ok {
		doc.Settings.Executors[QueueExecutor] = queueAddress
	}
	r.Settings = doc.Settings
}
