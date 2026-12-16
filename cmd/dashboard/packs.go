package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// A workflow pack installed on this machine lists its workflows in manifest.yaml.
// awf v0.13.1 answers /api/workflows with the global workflows only, so the
// dashboard merges the installed packs into that answer. Names repeat across
// packs: the scope is the pack name.
type packManifest struct {
	Name      string   `yaml:"name"`
	Version   string   `yaml:"version"`
	Workflows []string `yaml:"workflows"`
}

type workflowHeader struct {
	Name        string `yaml:"name"`
	Version     string `yaml:"version"`
	Description string `yaml:"description"`
}

type workflowSummary struct {
	Name        string `json:"name"`
	Scope       string `json:"scope"`
	Workflow    string `json:"workflow,omitempty"`
	Description string `json:"description,omitempty"`
	Version     string `json:"version,omitempty"`
	Source      string `json:"source,omitempty"`
}

var (
	packNameRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	packWorkflowRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// workflowPacksDir is the installed pack directory, overridden by DOTS_PACK_DIR
// like bin/pack and bin/run.
func workflowPacksDir() string {
	if dir := os.Getenv("DOTS_PACK_DIR"); dir != "" {
		return dir
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "awf", "workflow-packs")
}

// installedPackWorkflows reads each installed pack's manifest and the YAML
// header of every workflow it names. A missing or invalid file is skipped.
func installedPackWorkflows() []workflowSummary {
	root := workflowPacksDir()
	if root == "" {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := []workflowSummary{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		var man packManifest
		if yaml.Unmarshal([]byte(readFile(filepath.Join(dir, "manifest.yaml"), 1<<20)), &man) != nil {
			continue
		}
		pack := strings.TrimSpace(man.Name)
		if pack == "" {
			pack = entry.Name()
		}
		if !packNameRE.MatchString(pack) {
			continue
		}
		seen := map[string]bool{}
		for _, name := range man.Workflows {
			name = strings.TrimSpace(name)
			if !packWorkflowRE.MatchString(name) || seen[name] {
				continue
			}
			seen[name] = true
			data, err := os.ReadFile(filepath.Join(dir, "workflows", name+".yaml"))
			if err != nil {
				continue
			}
			var head workflowHeader
			if yaml.Unmarshal(data, &head) != nil {
				continue
			}
			version := strings.TrimSpace(head.Version)
			if version == "" {
				version = strings.TrimSpace(man.Version)
			}
			out = append(out, workflowSummary{
				Name: name, Scope: pack, Workflow: name,
				Description: strings.TrimSpace(head.Description),
				Version: version, Source: "pack",
			})
		}
	}
	return out
}

// workflowsList answers GET /awf/api/workflows with awf's list plus the
// installed pack workflows. It keeps awf as the source of the global ones and
// fails when awf cannot answer, as the proxy did.
func (d *dash) workflowsList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	url := strings.TrimRight(d.awf, "/") + "/api/workflows"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{"error": "awf unreachable at " + d.awf + ": " + err.Error()})
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{"error": "awf unreachable at " + d.awf + ": " + err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("awf answered HTTP %d", resp.StatusCode)})
		return
	}
	var payload struct {
		Body struct {
			Workflows []workflowSummary `json:"workflows"`
		} `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{"error": "awf answered an invalid workflow list: " + err.Error()})
		return
	}
	if payload.Body.Workflows == nil {
		payload.Body.Workflows = []workflowSummary{}
	}
	installedList := installedPackWorkflows()
	installed := map[string]workflowSummary{}
	for _, wf := range installedList {
		installed[wf.Scope+"/"+wf.Name] = wf
	}
	workflows := []workflowSummary{}
	seen := map[string]bool{}
	for _, wf := range payload.Body.Workflows {
		// A newer awf names a pack workflow "pack/name": the page uses the
		// bare name and the scope separately.
		if wf.Workflow != "" && wf.Scope != "" && wf.Name == wf.Scope+"/"+wf.Workflow {
			wf.Name = wf.Workflow
		}
		key := wf.Scope + "/" + wf.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		if pack, ok := installed[key]; ok {
			wf.Source = "pack"
			if wf.Version == "" {
				wf.Version = pack.Version
			}
			if wf.Description == "" {
				wf.Description = pack.Description
			}
			if wf.Workflow == "" {
				wf.Workflow = pack.Workflow
			}
		}
		workflows = append(workflows, wf)
	}
	for _, wf := range installedList {
		key := wf.Scope + "/" + wf.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		workflows = append(workflows, wf)
	}
	active := os.Getenv("DOTS_PACK")
	if active == "" {
		active = packEnv("DOTS_PACK")
	}
	slices.SortFunc(workflows, func(a, b workflowSummary) int {
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		if (a.Scope == active) != (b.Scope == active) {
			if a.Scope == active {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Scope, b.Scope)
	})
	writeJSON(w, map[string]any{"body": map[string]any{"workflows": workflows}})
}