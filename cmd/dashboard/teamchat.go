package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

// teamMessage is one line of state/team/<channel>.jsonl, appended by bin/team or by the page.
// A message is one role's observation, never an order for the next role. `to` names the member
// it is aimed at and `reply_to` the message it answers: both are written, never guessed.
type teamMessage struct {
	At      string `json:"at"`
	ID      string `json:"id"`
	Channel string `json:"channel"`
	Role    string `json:"role"`
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Ref     string `json:"ref"`
	To      string `json:"to"`
	ReplyTo string `json:"reply_to"`
	Body    string `json:"body"`
}

// teamMember is one entry of team.yaml as the page shows it.
type teamMember struct {
	Role   string   `yaml:"role" json:"role"`
	Agent  string   `yaml:"agent" json:"agent,omitempty"`
	Duties []string `yaml:"duties" json:"duties,omitempty"`
	Repos  []string `yaml:"repos" json:"repos,omitempty"`
	MayAct []string `yaml:"may_act" json:"may_act,omitempty"`
	Human  bool     `yaml:"human" json:"human,omitempty"`
}

// teamRoster is the part of team.yaml the page needs: who speaks, and in what order.
type teamRoster struct {
	Team    string       `yaml:"team" json:"team"`
	Channel string       `yaml:"channel" json:"channel"`
	Cadence string       `yaml:"cadence" json:"cadence"`
	Hours   string       `yaml:"hours" json:"hours"`
	Members []teamMember `yaml:"members" json:"members"`
}

var teamNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,20}$`)

// A channel is named after its subject (w-owner-repo-n), so it is longer than a role name.
var teamChannelRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,60}$`)

// A message id is its timestamp plus four hex digits: bin/team and the page build it the same way.
var teamIDRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]{10,20}Z-[0-9a-f]{4}$`)

// teamChat reads the channel: what the roles said, oldest first, for one period.
func (d *dash) teamChat(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from := teamTime(q.Get("from"), false)
	to := teamTime(q.Get("to"), true)
	limit := 400
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 5000 {
		limit = n
	}
	msgs := d.readTeamMessages(q.Get("channel"), from, to)
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	if msgs == nil {
		msgs = []teamMessage{}
	}
	writeJSON(w, map[string]any{"messages": msgs, "roster": d.readRoster(), "channels": d.teamChannels()})
}

// teamSay is the owner writing into the channel as the PO, from the page. The
// writer is the same file bin/team appends to, under the same lock.
func (d *dash) teamSay(w http.ResponseWriter, r *http.Request) {
	if !d.jsonWrite(w, r) {
		return
	}
	var in struct {
		Channel string `json:"channel"`
		Role    string `json:"role"`
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
		To      string `json:"to"`
		ReplyTo string `json:"reply_to"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<17)).Decode(&in); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "the body is not JSON: " + err.Error()})
		return
	}
	roster := d.readRoster()
	if in.Channel == "" {
		in.Channel = roster.Channel
	}
	if in.Channel == "" {
		in.Channel = "core"
	}
	if in.Role == "" {
		in.Role = "po"
	}
	if in.Kind == "" {
		in.Kind = "say"
	}
	in.Body = strings.TrimSpace(in.Body)
	var bad []string
	if !teamChannelRE.MatchString(in.Channel) {
		bad = append(bad, "channel")
	}
	if !teamNameRE.MatchString(in.Role) {
		bad = append(bad, "role")
	}
	if in.To != "" && !teamNameRE.MatchString(in.To) {
		bad = append(bad, "to")
	}
	if in.ReplyTo != "" && !teamIDRE.MatchString(in.ReplyTo) {
		bad = append(bad, "reply_to")
	}
	switch in.Kind {
	case "say", "ask", "verdict", "action", "note":
	default:
		bad = append(bad, "kind")
	}
	if in.Body == "" {
		bad = append(bad, "body")
	}
	if len(bad) > 0 {
		writeJSONStatus(w, 422, map[string]string{"error": "missing or invalid: " + strings.Join(bad, ", ")})
		return
	}
	if len(in.Body) > 8000 {
		in.Body = in.Body[:8000]
	}
	if len(roster.Members) > 0 && !rosterHasRole(roster, in.Role) {
		writeJSONStatus(w, 422, map[string]string{"error": "unknown role: " + in.Role})
		return
	}
	if err := d.appendTeamMessage(in.Channel, in.Role, in.Kind, in.Subject, in.To, in.ReplyTo, in.Body); err != nil {
		writeJSONStatus(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"ok": "1"})
}

func rosterHasRole(r teamRoster, role string) bool {
	for _, m := range r.Members {
		if m.Role == role {
			return true
		}
	}
	return false
}

// rosterPath is the roster in force: the frame's when the machine has one, else the checkout's
// (docs/team.md, "A local frame"). bin/team resolves it the same way.
func (d *dash) rosterPath() string {
	frame := os.Getenv("DOTS_FRAME")
	if frame == "" {
		cfg, err := os.UserConfigDir()
		if err == nil {
			frame = filepath.Join(cfg, "dots", "frame")
		}
	}
	if frame != "" {
		p := filepath.Join(frame, "team.yaml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(d.root, "team.yaml")
}

func (d *dash) readRoster() teamRoster {
	var r teamRoster
	b, err := os.ReadFile(d.rosterPath())
	if err != nil {
		return r
	}
	_ = yaml.Unmarshal(b, &r)
	return r
}

// teamChannels lists the channels with a message, one file per subject, so the page can offer
// them. `core` comes first: it is where a conversation without a subject lands.
func (d *dash) teamChannels() []string {
	out := []string{"core"}
	entries, err := os.ReadDir(filepath.Join(d.state, "team"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		ch := strings.TrimSuffix(name, ".jsonl")
		if ch != "core" {
			out = append(out, ch)
		}
	}
	sort.Strings(out[1:])
	return out
}

// readTeamMessages reads the JSONL of one channel, or of every channel. A line
// that does not parse is skipped: a half-written message is not a message.
func (d *dash) readTeamMessages(channel string, from, to time.Time) []teamMessage {
	dir := filepath.Join(d.state, "team")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type stamped struct {
		at time.Time
		m  teamMessage
	}
	var all []stamped
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		if channel != "" && strings.TrimSuffix(name, ".jsonl") != channel {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var m teamMessage
			if json.Unmarshal([]byte(line), &m) != nil {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, m.At)
			if err != nil {
				continue
			}
			if !from.IsZero() && at.Before(from) {
				continue
			}
			if !to.IsZero() && at.After(to) {
				continue
			}
			all = append(all, stamped{at, m})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
	out := make([]teamMessage, len(all))
	for i, s := range all {
		out[i] = s.m
	}
	return out
}

// appendTeamMessage takes the same lock bin/team takes on the channel file, and writes the same
// shape: every key, an id, `at` in milliseconds. A person's message and a role's message must be
// indistinguishable to every reader.
func (d *dash) appendTeamMessage(channel, role, kind, subject, to, replyTo, body string) error {
	dir := filepath.Join(d.state, "team")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, channel+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	at := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	line, err := json.Marshal(teamMessage{
		At:      at,
		ID:      at + "-" + fmt.Sprintf("%04x", rand.Uint32()&0xffff), //nolint:gosec // a message id, not a secret
		Channel: channel,
		Role:    role,
		Kind:    kind,
		Subject: subject,
		To:      to,
		ReplyTo: replyTo,
		Body:    body,
	})
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// teamTime reads an RFC 3339 instant or a plain day. The end of a day is the last
// instant of that day, so a period written as dates includes both ends.
func teamTime(s string, end bool) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if end {
			return t.Add(24*time.Hour - time.Nanosecond)
		}
		return t
	}
	return time.Time{}
}
