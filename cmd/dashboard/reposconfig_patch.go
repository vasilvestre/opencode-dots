package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"opencode-dots/internal/repos"
)

type reposPatch struct {
	Op   string `json:"op"`   // "set" (default), "add", "remove", "default_provider"
	Repo string `json:"repo"` // owner/name
	Key  string `json:"key"`
	// Feature names the watcher feature a "rules" change is for.
	Feature string `json:"feature"`
	Value   any    `json:"value"` // bool for a toggle, string for provider and checkout, null to clear
}

func (d *dash) patchReposConfig(w http.ResponseWriter, r *http.Request) {
	if !d.trustedRequest(r) {
		http.Error(w, "refused origin", http.StatusForbidden)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return
	}
	var p reposPatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&p); err != nil {
		http.Error(w, "bad body: "+err.Error(), http.StatusBadRequest)
		return
	}
	// The repository and the key or operation, never the value.
	auditTarget(r, p.Repo+" "+cmp.Or(p.Key, p.Op))
	d.editMu.Lock()
	defer d.editMu.Unlock()

	abs := d.reposConfigPath()
	data, err := os.ReadFile(abs)
	if err != nil {
		msg := "cannot read repos.yaml: " + err.Error()
		status := http.StatusInternalServerError
		if os.IsNotExist(err) {
			msg, status = "repos.yaml does not exist yet: copy repos.example.yaml to repos.yaml", http.StatusNotFound
		}
		writeJSONStatus(w, status, map[string]string{"error": msg})
		return
	}
	next, err := applyReposPatch(data, p)
	if err != nil {
		writeJSONStatus(w, statusOf(err), map[string]string{"error": err.Error()})
		return
	}
	if bytes.Equal(next, data) {
		cfg, err := buildReposConfig(data)
		if err != nil {
			writeJSONStatus(w, statusOf(err), map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"changed": false, "config": cfg})
		return
	}
	generated, err := repos.Build(next, d.root, repos.Settings{})
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	backup, err := backupFile(abs)
	if err != nil {
		http.Error(w, "backup failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := atomicWrite(abs, next); err != nil {
		http.Error(w, "write failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	changed, err := repos.Write(d.root, generated)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{
			"error": "repos.yaml saved, generated files not refreshed (already rewritten: [" + strings.Join(changed, " ") + "]); change it again to finish: " + err.Error(),
		})
		return
	}
	cfg, err := buildReposConfig(next)
	if err != nil {
		writeJSONStatus(w, statusOf(err), map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"changed": true, "backup": backup, "generated": changed, "config": cfg})
}

// applyReposPatch edits the parsed document and writes it again with Document.Marshal. A change
// that leaves the document as it was returns data untouched, so a no-op keeps the file as it is.
func applyReposPatch(data []byte, p reposPatch) ([]byte, error) {
	doc, err := repos.Parse(data)
	if err != nil {
		return nil, httpError{http.StatusUnprocessableEntity, err.Error()}
	}
	if !repoless[p.Op] && !repoNameOK.MatchString(p.Repo) {
		return nil, httpError{http.StatusBadRequest, fmt.Sprintf("%q is not an owner/repo name", p.Repo)}
	}
	before, err := doc.Marshal()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(doc.Repos, func(e repos.Entry) bool { return e.Name == p.Repo })
	switch p.Op {
	case "default_provider":
		name, _ := p.Value.(string)
		switch {
		case name == "":
			delete(doc.Defaults, "provider")
		case slices.Contains(defaultProviders, name):
			doc.Defaults["provider"] = name
		default:
			return nil, httpError{http.StatusBadRequest, "the default agent is opencode or claude: \"any\" is set on a repository that has an executor"}
		}
	case "settings":
		if err := setSetting(doc, p); err != nil {
			return nil, err
		}
	case "default_authors":
		if err := setDefaultAuthors(doc, p); err != nil {
			return nil, err
		}
	case "add":
		if i >= 0 {
			return nil, httpError{http.StatusConflict, p.Repo + " is already listed"}
		}
		doc.Repos = append(doc.Repos, repos.Entry{Name: p.Repo, Config: map[string]any{}})
	case "remove":
		if i < 0 {
			return nil, httpError{http.StatusNotFound, p.Repo + " is not listed"}
		}
		doc.Repos = slices.Delete(doc.Repos, i, i+1)
	case "", "set":
		if i < 0 {
			return nil, httpError{http.StatusNotFound, p.Repo + " is not listed"}
		}
		if err := setKey(doc, doc.Repos[i].Config, p); err != nil {
			return nil, err
		}
	default:
		return nil, httpError{http.StatusBadRequest, "unknown op " + p.Op}
	}
	after, err := doc.Marshal()
	if err != nil {
		return nil, err
	}
	if bytes.Equal(before, after) {
		return data, nil
	}
	return after, nil
}

// setSetting edits the settings the page owns; repos.Settings.Set holds the rules.
func setSetting(doc *repos.Document, p reposPatch) error {
	if err := doc.Settings.Set(p.Key, p.Value); err != nil {
		return httpError{http.StatusBadRequest, err.Error()}
	}
	return nil
}

// setDefaultAuthors writes defaults.<feature>.ignore_authors or only_authors: the authors every
// repository inherits, which a repository's own rule can still replace.
func setDefaultAuthors(doc *repos.Document, p reposPatch) error {
	if _, ok := repos.WatchSchemaOf(p.Feature); !ok {
		return httpError{http.StatusBadRequest, fmt.Sprintf("%q has no author lists", p.Feature)}
	}
	if p.Key != "ignore_authors" && p.Key != "only_authors" {
		return httpError{http.StatusBadRequest, "authors are ignore_authors or only_authors"}
	}
	names := repos.Projects(p.Value) // a list of strings, whatever they name
	if p.Value != nil && names == nil {
		return httpError{http.StatusBadRequest, p.Key + " takes a list of logins"}
	}
	names = slices.DeleteFunc(names, func(s string) bool { return strings.TrimSpace(s) == "" })
	block, _ := doc.Defaults[p.Feature].(map[string]any)
	if block == nil {
		block = map[string]any{}
	}
	if len(names) == 0 {
		delete(block, p.Key)
	} else {
		items := make([]any, len(names))
		for i, n := range names {
			items[i] = strings.TrimSpace(n)
		}
		block[p.Key] = items
	}
	if len(block) == 0 {
		delete(doc.Defaults, p.Feature)
	} else {
		doc.Defaults[p.Feature] = block
	}
	return nil
}

func setKey(doc *repos.Document, cfg map[string]any, p reposPatch) error {
	switch {
	case slices.Contains(toggles, p.Key):
		on, ok := p.Value.(bool)
		if !ok {
			return httpError{http.StatusBadRequest, p.Key + " takes true or false"}
		}
		fromProfile := profileEnables(doc, cfg, p.Key)
		cur, own := cfg[p.Key]
		switch {
		case on && (own && cur != false || fromProfile && !own):
			// already on, keep its options
		case on:
			cfg[p.Key] = true
		case fromProfile: // a profile key needs an explicit false
			cfg[p.Key] = false
		default:
			delete(cfg, p.Key)
		}
	case p.Key == "rules":
		return setRules(cfg, p)
	case p.Key == "auto_merge":
		return setAutoMerge(doc, cfg, p)
	case p.Key == "autonomy" || p.Key == "identity":
		return setChoice(cfg, p.Key, p.Value, map[string][]string{"autonomy": autonomyLevels, "identity": identityLevels}[p.Key])
	case p.Key == "jira" || p.Key == "sentry":
		// A name or a list of names; the format is checked when the document is built.
		list := repos.Projects(p.Value)
		if _, isString := p.Value.(string); p.Value != nil && !isString && list == nil {
			return httpError{http.StatusBadRequest, p.Key + " takes a project name or a list of them"}
		}
		list = slices.DeleteFunc(list, func(s string) bool { return strings.TrimSpace(s) == "" })
		switch len(list) {
		case 0:
			delete(cfg, p.Key)
		case 1:
			cfg[p.Key] = strings.TrimSpace(list[0])
		default:
			items := make([]any, len(list))
			for i, name := range list {
				items[i] = strings.TrimSpace(name)
			}
			cfg[p.Key] = items
		}
	case p.Key == "circuit_breaker" || p.Key == "advisories":
		on, ok := p.Value.(bool)
		if !ok {
			return httpError{http.StatusBadRequest, p.Key + " takes true or false"}
		}
		switch {
		case on:
			cfg[p.Key] = true
		case profileEnables(doc, cfg, p.Key):
			cfg[p.Key] = false
		default:
			delete(cfg, p.Key)
		}
	case p.Key == "budget":
		if p.Value == nil {
			delete(cfg, "budget")
			return nil
		}
		n, ok := toFloat(p.Value)
		if !ok {
			return httpError{http.StatusBadRequest, "budget takes a number of dollars per day, or null"}
		}
		cfg["budget"] = map[string]any{"daily_usd": n}
	case p.Key == "sandbox":
		on, ok := p.Value.(bool)
		if !ok {
			return httpError{http.StatusBadRequest, "sandbox takes true or false"}
		}
		switch {
		case on && cfg["sandbox"] != nil && cfg["sandbox"] != false:
			// already on, keep its options
		case on:
			cfg["sandbox"] = true
		case profileEnables(doc, cfg, p.Key):
			cfg["sandbox"] = false
		default:
			delete(cfg, "sandbox")
		}
	case p.Key == "sandbox_command":
		return setSandboxCommand(cfg, p.Value)
	case p.Key == "runs_on":
		if p.Value == "server" && cfg["provider"] == "any" {
			delete(cfg, "provider") // back on this machine, no worker chooses
		}
		if p.Value == "server" {
			p.Value = nil
		}
		return setChoice(cfg, "runs_on", p.Value, []string{"workers"})
	case p.Key == "provider":
		if p.Value == nil || p.Value == "" {
			delete(cfg, "provider")
			return nil
		}
		if s, ok := p.Value.(string); !ok || !slices.Contains(providers, s) {
			return httpError{http.StatusBadRequest, "provider must be opencode, claude or any"}
		}
		cfg["provider"] = p.Value
	default:
		return httpError{http.StatusBadRequest, fmt.Sprintf("the table does not edit %q: use the repos.yaml editor", p.Key)}
	}
	return nil
}

// setChoice writes a key that takes one of a few words; null or "" removes it.
func setChoice(cfg map[string]any, key string, value any, allowed []string) error {
	if value == nil || value == "" {
		delete(cfg, key)
		return nil
	}
	name, _ := value.(string)
	if !slices.Contains(allowed, name) {
		return httpError{http.StatusBadRequest, fmt.Sprintf("%s must be one of %s", key, strings.Join(allowed, ", "))}
	}
	cfg[key] = name
	return nil
}

// setSandboxCommand sets sandbox.test.command and leaves the rest of the block alone. An empty
// command removes it (and the test block, once empty); the block stays, since it still switches
// the check on.
func setSandboxCommand(cfg map[string]any, value any) error {
	cmd, ok := value.(string)
	if !ok && value != nil {
		return httpError{http.StatusBadRequest, "the sandbox command is a string"}
	}
	block, _ := cfg["sandbox"].(map[string]any)
	if block == nil {
		if cfg["sandbox"] != true {
			return httpError{http.StatusConflict, "the sandbox is off on this repository: switch it on first"}
		}
		block = map[string]any{}
	}
	test, _ := block["test"].(map[string]any)
	if test == nil {
		test = map[string]any{}
	}
	if cmd == "" {
		delete(test, "command")
	} else {
		test["command"] = cmd
	}
	if len(test) == 0 {
		delete(block, "test")
	} else {
		block["test"] = test
	}
	if len(block) == 0 {
		cfg["sandbox"] = true
	} else {
		cfg["sandbox"] = block
	}
	return nil
}

// profileEnables reports whether one of the repository's `use` profiles switches the key on.
func profileEnables(doc *repos.Document, cfg map[string]any, key string) bool {
	for _, name := range useNames(cfg["use"]) {
		if v, ok := doc.Profiles[name][key]; ok && v != false {
			return true
		}
	}
	return false
}

// setRules writes the rules of a watcher feature: `true` for one empty rule, a block for one, a
// list for several. The feature must be one the table knows.
func setRules(cfg map[string]any, p reposPatch) error {
	if _, ok := repos.WatchSchemaOf(p.Feature); !ok {
		return httpError{http.StatusBadRequest, fmt.Sprintf("%q has no rules to edit", p.Feature)}
	}
	list, ok := p.Value.([]any)
	if !ok || len(list) == 0 {
		return httpError{http.StatusBadRequest, "rules take a non-empty list"}
	}
	rules := make([]any, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return httpError{http.StatusBadRequest, "each rule must be an object"}
		}
		rule := map[string]any{}
		for k, v := range m {
			if v != nil {
				rule[k] = v
			}
		}
		if len(rule) == 0 {
			rules = append(rules, true)
		} else {
			rules = append(rules, rule)
		}
	}
	if len(rules) == 1 {
		cfg[p.Feature] = rules[0]
	} else {
		cfg[p.Feature] = rules
	}
	return nil
}

// setAutoMerge sets tend's auto_merge, turning `tend: true` into a block.
func setAutoMerge(doc *repos.Document, cfg map[string]any, p reposPatch) error {
	on, ok := p.Value.(bool)
	if !ok {
		return httpError{http.StatusBadRequest, "auto_merge takes true or false"}
	}
	cur, own := cfg["tend"]
	tend, isMap := cur.(map[string]any)
	switch {
	case !own && !profileEnables(doc, cfg, "tend"):
		return httpError{http.StatusConflict, "tend is switched off on this repository: tick Tend first"}
	case !own || cur == true: // from a profile or a bare true: an own block with auto_merge overrides it
		tend = map[string]any{}
	case cur == false:
		return httpError{http.StatusConflict, "tend is switched off on this repository"}
	case !isMap:
		return httpError{http.StatusUnprocessableEntity, "tend has a shape the table does not edit"}
	}
	switch {
	case on:
		tend["auto_merge"] = true
	case profileAutoMerge(doc, cfg): // an inherited auto_merge is only switched off by saying false
		tend["auto_merge"] = false
	default:
		delete(tend, "auto_merge")
	}
	cfg["tend"] = tend // an empty block is written as true
	return nil
}

// profileAutoMerge reports whether a `use` profile sets tend.auto_merge to true.
func profileAutoMerge(doc *repos.Document, cfg map[string]any) bool {
	for _, name := range useNames(cfg["use"]) {
		if tend, _ := doc.Profiles[name]["tend"].(map[string]any); tend["auto_merge"] == true {
			return true
		}
	}
	return false
}
