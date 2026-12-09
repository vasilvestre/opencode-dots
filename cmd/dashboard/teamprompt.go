package main

// A prompt is the part of the team a role cannot check by reading code: the wording decides what
// every turn does. A role may draft a replacement, the owner sees it as a diff and applies it.
// The proposal is a file, the apply is an owner write, and the frame wins over the checkout
// (docs/team.md, "A local frame"), so an accepted draft never needs a merge.

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// teamPromptProposal is one draft, as bin/team prompt add writes it.
type teamPromptProposal struct {
	ID      string `json:"id"`
	At      string `json:"at"`
	Role    string `json:"role"`
	Channel string `json:"channel"`
	Why     string `json:"why"`
	File    string `json:"file"`
}

// The id names the file, so it points at nothing outside the proposals directory.
var teamPromptIDRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]{10,20}Z-[a-z][a-z0-9-]{0,20}$`)

func (d *dash) promptsDir() string { return filepath.Join(d.state, "team", "prompts") }

// promptTarget is the file an accepted draft replaces: the frame's copy when the machine has a
// frame, else the checkout's.
func (d *dash) promptTarget() string {
	frame := os.Getenv("DOTS_FRAME")
	if frame == "" {
		if cfg, err := os.UserConfigDir(); err == nil {
			frame = filepath.Join(cfg, "dots", "frame")
		}
	}
	if frame != "" {
		if _, err := os.Stat(frame); err == nil {
			return filepath.Join(frame, "prompts", "team-turn.md")
		}
	}
	return filepath.Join(d.root, "prompts", "team-turn.md")
}

// promptInForce is the text that decides the next turn: the frame copy when it exists, else the
// checkout's. Reading the checkout for the diff while the frame holds another text would show a
// draft against a prompt nobody runs.
func (d *dash) promptInForce() string {
	frame := os.Getenv("DOTS_FRAME")
	if frame == "" {
		if cfg, err := os.UserConfigDir(); err == nil {
			frame = filepath.Join(cfg, "dots", "frame")
		}
	}
	if frame != "" {
		p := filepath.Join(frame, "prompts", "team-turn.md")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(d.root, "prompts", "team-turn.md")
}

func (d *dash) readPromptProposals() []teamPromptProposal {
	out := []teamPromptProposal{}
	f, err := os.Open(filepath.Join(d.promptsDir(), "index.jsonl"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		var p teamPromptProposal
		if json.Unmarshal(sc.Bytes(), &p) != nil || !teamPromptIDRE.MatchString(p.ID) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// teamPrompts lists the drafts with their diff against the prompt in force. A diff is what makes
// the draft checkable: a full replacement reads as a new text, and the change hides in it.
func (d *dash) teamPrompts(w http.ResponseWriter, r *http.Request) {
	target := d.promptInForce()
	cur, _ := os.ReadFile(target)
	curFile := filepath.Join(d.promptsDir(), ".current.md")
	_ = atomicWrite(curFile, cur)
	type withDiff struct {
		teamPromptProposal
		Diff string `json:"diff"`
	}
	list := []withDiff{}
	for _, p := range d.readPromptProposals() {
		prop := filepath.Join(d.promptsDir(), p.ID+".md")
		cmd := exec.Command("diff", "-u", "--label", "current", "--label", "proposed", curFile, prop)
		out, _ := cmd.CombinedOutput()
		list = append(list, withDiff{teamPromptProposal: p, Diff: string(out)})
	}
	writeJSON(w, map[string]any{"proposals": list, "target": target})
}

// teamPromptApply writes a draft over the prompt in force, keeping the previous text beside it.
// The page asks the owner first; the server does not care who asked, only that it is the owner.
func (d *dash) teamPromptApply(w http.ResponseWriter, r *http.Request) {
	if !d.jsonWrite(w, r) {
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "the body is not JSON: " + err.Error()})
		return
	}
	if !teamPromptIDRE.MatchString(in.ID) {
		writeJSONStatus(w, 422, map[string]string{"error": "missing or invalid: id"})
		return
	}
	src := filepath.Join(d.promptsDir(), in.ID+".md")
	body, err := os.ReadFile(src)
	if err != nil {
		writeJSONStatus(w, 404, map[string]string{"error": "no such proposal: " + in.ID})
		return
	}
	target := d.promptTarget()
	if cur, err := os.ReadFile(target); err == nil {
		backup := target + ".bak-" + time.Now().UTC().Format("20060102T150405Z")
		if err := atomicWrite(backup, cur); err != nil {
			writeJSONStatus(w, 500, map[string]string{"error": "cannot back up the prompt: " + err.Error()})
			return
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		writeJSONStatus(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if err := atomicWrite(target, body); err != nil {
		writeJSONStatus(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"ok": "1", "target": strings.TrimSpace(target)})
}
