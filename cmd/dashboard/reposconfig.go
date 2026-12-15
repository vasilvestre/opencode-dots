package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"opencode-dots/internal/repos"
)

// The repositories table edits repos.yaml one key at a time: it parses the file, changes the
// decoded document and writes it again with Document.Marshal, so the first change reformats the
// file (comments are not kept; keys are sorted). Every change goes through repos.Build before it
// reaches the disk, exactly like a save from the editor: a refused change leaves the file as it was.

// toggles are the keys the table switches on and off with a checkbox.
var toggles = []string{"review", "reply", "fix_issue", "fix_ci", "rebase", "tend", "sync", "showcase"}

// providers are the values of a repository's `provider`; "any" leaves the choice to the worker that
// takes the job, so it needs an executor and is never a default for every repository.
var providers = []string{"opencode", "claude", "any"}

var defaultProviders = providers[:2]

// repoless are the operations on the file's own blocks, not on one repository.
var repoless = map[string]bool{"default_provider": true, "settings": true, "default_authors": true}

var repoNameOK = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type featureState struct {
	On bool `json:"on"`
	// Source says where the switch comes from: "repo" (the block says it),
	// "profile" (a `use` profile does) or "" when it is off.
	Source string `json:"source,omitempty"`
	// Custom marks a block or a list of rules: a checkbox can switch it off,
	// but not recreate its options, so the page asks before dropping them.
	Custom bool   `json:"custom,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Rules is what the block says, one object per watcher rule, before any
	// default is laid under it. Only the watcher features have it.
	Rules []any `json:"rules,omitempty"`
	// AutoMerge is tend's only option.
	AutoMerge *bool `json:"auto_merge,omitempty"`
}

// watchForm is what the rules dialog needs to know about a watcher feature.
type watchForm struct {
	repos.WatchSchema
	DefaultIgnore []any `json:"default_ignore,omitempty"`
	DefaultOnly   []any `json:"default_only,omitempty"`
}

type repoRow struct {
	Name     string                  `json:"name"`
	Use      []string                `json:"use,omitempty"`
	Features map[string]featureState `json:"features"`
	Provider string                  `json:"provider"`
	// ProviderSource is "repo", "default" or "" (the built-in opencode).
	ProviderSource string `json:"provider_source,omitempty"`
	Checkout       string `json:"checkout,omitempty"`
	// Executor names the worker queue that runs this repository's tasks; "any" needs one.
	Executor string `json:"executor,omitempty"`
	// RunsOn is "workers" when the repository's tasks go to the job queue, else "server".
	RunsOn string `json:"runs_on"`
	// Trust is the level of ADR 0032, empty for the default `open`.
	Trust string `json:"trust,omitempty"`
	// What the dot may do here and how it is held back; each is the effective value, after
	// defaults and profiles, so the page shows what the workflows will see.
	Autonomy       string   `json:"autonomy,omitempty"`
	Identity       string   `json:"identity,omitempty"`
	CircuitBreaker bool     `json:"circuit_breaker,omitempty"`
	BudgetUSD      *float64 `json:"budget_usd,omitempty"`
	Sandbox        *sandbox `json:"sandbox,omitempty"`
	// Work sources polled for this repository: the Jira project key and the Sentry project.
	Jira       []string `json:"jira,omitempty"`
	Sentry     []string `json:"sentry,omitempty"`
	Advisories bool     `json:"advisories,omitempty"`
	// Origins says where the row comes from: "local", "worker" (this machine's worker serves it)
	// or the name of an instance of settings.executors. A row with no "local" is read-only here.
	Origins []string `json:"origins"`
}

// sandbox is the part of the `sandbox` block the page edits: the test command. The rest of the
// block (image, dockerfile, limits) is shown as a summary and kept as it is on a save.
type sandbox struct {
	Command string `json:"command,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

var (
	autonomyLevels = []string{"observe", "propose", "act", "auto"}
	identityLevels = []string{"off", "marker", "signed"}
)

type reposConfig struct {
	Repos     []repoRow `json:"repos"`
	Profiles  []string  `json:"profiles"`
	Toggles   []string  `json:"toggles"`
	Providers []string  `json:"providers"`
	// DefaultProviders are the agents offered as the default for every repository.
	DefaultProviders []string `json:"default_providers"`
	// DefaultProvider is defaults.provider of repos.yaml, empty for the built-in opencode.
	DefaultProvider string `json:"default_provider"`
	// Settings is the machine's own block of repos.yaml (watcher knobs, trust, executors).
	Settings repos.Settings       `json:"settings"`
	Forms    map[string]watchForm `json:"forms"`
	// Instances are the other dashboards this one reaches: whether each answered, and its address.
	Instances []instanceState `json:"instances"`
}

func (d *dash) reposConfigPath() string { return filepath.Join(d.root, repos.SourceFile) }

func (d *dash) reposConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg, err := d.readReposConfig(r)
		if err != nil {
			writeJSONStatus(w, statusOf(err), map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, cfg)
	case http.MethodPatch:
		d.patchReposConfig(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type httpError struct {
	status int
	msg    string
}

func (e httpError) Error() string { return e.msg }

func statusOf(err error) int {
	var he httpError
	if errors.As(err, &he) {
		return he.status
	}
	return http.StatusInternalServerError
}

// readReposConfig reads repos.yaml and adds what the worker and the other instances hold, so the
// page shows every repository this dot reaches in one list.
func (d *dash) readReposConfig(r *http.Request) (*reposConfig, error) {
	data, err := os.ReadFile(d.reposConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, httpError{http.StatusNotFound, "repos.yaml does not exist yet: copy repos.example.yaml to repos.yaml"}
		}
		return nil, err
	}
	cfg, err := buildReposConfig(data)
	if err != nil {
		return nil, err
	}
	d.mergeInstances(cfg, r)
	return cfg, nil
}

func buildReposConfig(data []byte) (*reposConfig, error) {
	doc, err := repos.Parse(data)
	if err != nil {
		return nil, httpError{http.StatusUnprocessableEntity, err.Error()}
	}
	resolved, err := repos.Resolve(doc)
	if err != nil {
		return nil, httpError{http.StatusUnprocessableEntity, err.Error()}
	}
	cfg := &reposConfig{Repos: []repoRow{}, Profiles: []string{}, Toggles: toggles, Providers: providers, DefaultProviders: defaultProviders, Forms: map[string]watchForm{}, Instances: []instanceState{}}
	for _, key := range toggles {
		if schema, ok := repos.WatchSchemaOf(key); ok {
			form := watchForm{WatchSchema: schema}
			if def, ok := doc.Defaults[key].(map[string]any); ok {
				form.DefaultIgnore, _ = def["ignore_authors"].([]any)
				form.DefaultOnly, _ = def["only_authors"].([]any)
			}
			cfg.Forms[key] = form
		}
	}
	cfg.DefaultProvider, _ = doc.Defaults["provider"].(string)
	cfg.Settings = doc.Settings
	for name := range doc.Profiles {
		cfg.Profiles = append(cfg.Profiles, name)
	}
	slices.Sort(cfg.Profiles)
	for i, entry := range doc.Repos {
		res := resolved[i]
		row := repoRow{Name: entry.Name, Features: map[string]featureState{}, Provider: "opencode"}
		row.Use = append(row.Use, useNames(entry.Config["use"])...)
		for _, key := range toggles {
			st := featureState{}
			if v, on := res.Value(key); on {
				st.On = true
				own, hasOwn := entry.Config[key]
				switch {
				case hasOwn:
					st.Source = "repo"
					st.Custom = isCustom(own)
					st.Detail = flowText(own)
				default:
					st.Source = "profile"
					st.Custom = isCustom(v)
					st.Detail = flowText(v)
				}
				if _, isWatch := cfg.Forms[key]; isWatch {
					st.Rules = ruleList(rawFeature(doc, entry, key))
				}
				if key == "tend" {
					m, _ := v.(map[string]any)
					auto, _ := m["auto_merge"].(bool)
					st.AutoMerge = &auto
				}
			}
			row.Features[key] = st
		}
		if v, _ := res.Value("provider"); v != nil {
			name, _ := v.(string)
			if name != "" {
				row.Provider = name
			}
			if _, own := entry.Config["provider"]; own {
				row.ProviderSource = "repo"
			} else {
				row.ProviderSource = "default"
			}
		}
		if v, _ := res.Value("checkout"); v != nil {
			row.Checkout, _ = v.(string)
		}
		if v, _ := res.Value("trust"); v != nil {
			row.Trust, _ = v.(string)
		}
		row.Autonomy = stringValue(res, "autonomy")
		row.Identity = stringValue(res, "identity")
		row.Executor = stringValue(res, "executor")
		row.RunsOn = cmp.Or(stringValue(res, "runs_on"), "server")
		row.Jira = projectsValue(res, "jira")
		row.Sentry = projectsValue(res, "sentry")
		if v, _ := res.Value("advisories"); v != nil && v != false {
			row.Advisories = true
		}
		if v, _ := res.Value("circuit_breaker"); v != nil && v != false {
			row.CircuitBreaker = true
		}
		if v, _ := res.Value("budget"); v != nil {
			if m, ok := v.(map[string]any); ok {
				if n, ok := toFloat(m["daily_usd"]); ok {
					row.BudgetUSD = &n
				}
			}
		}
		if v, on := res.Value("sandbox"); on && v != false && v != nil {
			sb := &sandbox{}
			if m, ok := v.(map[string]any); ok {
				if test, ok := m["test"].(map[string]any); ok {
					sb.Command, _ = test["command"].(string)
					var parts []string
					for _, k := range []string{"image", "dockerfile", "target"} {
						if x, _ := test[k].(string); x != "" {
							parts = append(parts, x)
						}
					}
					sb.Detail = strings.Join(parts, " · ")
				}
			}
			row.Sandbox = sb
		}
		cfg.Repos = append(cfg.Repos, row)
	}
	return cfg, nil
}

func stringValue(res *repos.Resolved, key string) string {
	v, _ := res.Value(key)
	s, _ := v.(string)
	return s
}

// projectsValue is the project list of a tracker key: one repository may take several projects.
func projectsValue(res *repos.Resolved, key string) []string {
	v, _ := res.Value(key)
	return repos.Projects(v)
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

// rawFeature is what the repository's block says for a key, else what its first
// profile that sets it says: the value before defaults are laid under it.
func rawFeature(doc *repos.Document, entry repos.Entry, key string) any {
	if v, ok := entry.Config[key]; ok {
		return v
	}
	for _, name := range useNames(entry.Config["use"]) {
		if v, ok := doc.Profiles[name][key]; ok {
			return v
		}
	}
	return nil
}

// ruleList normalises a watcher value to one object per rule: true is an empty
// rule, a block is one rule, a list holds one per item.
func ruleList(v any) []any {
	switch x := v.(type) {
	case map[string]any:
		return []any{x}
	case []any:
		out := make([]any, 0, len(x))
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			} else {
				out = append(out, map[string]any{})
			}
		}
		return out
	}
	return []any{map[string]any{}}
}

func useNames(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func isCustom(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		return len(x) > 0
	case []any:
		return true
	}
	return false
}

func flowText(v any) string {
	if !isCustom(v) {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}
