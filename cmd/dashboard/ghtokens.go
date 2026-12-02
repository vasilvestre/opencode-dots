package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The per-owner GitHub tokens (ADR 0056), written from the dashboard and never read back. The
// handler passes the token to bin/gh-tokens on its standard input, which encrypts it; an answer
// carries owner names and a state, never a value, and the audit entry holds the owner only.

var ghOwnerRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// verifyGitHubToken asks GitHub whose token this is. A variable so a test needs no network.
var verifyGitHubToken = func(token string) (string, error) {
	req, _ := http.NewRequest(http.MethodGet, "https://api.github.com/user", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return "", errGitHubUnreachable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errGitHubRefused
	}
	var u struct {
		Login string `json:"login"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<16)).Decode(&u)
	return u.Login, nil
}

type ghTokenError string

func (e ghTokenError) Error() string { return string(e) }

const (
	errGitHubUnreachable ghTokenError = "cannot reach GitHub to check the token"
	errGitHubRefused     ghTokenError = "GitHub refuses this token"
)

// ghCLIProbe says whether the `gh` the dot would use as a person is installed and signed in: missing, signed_out or
// ok, and the account when it is. A variable so a test needs no gh. Tokens of the environment are removed first, as
// the shim does in human mode (ADR 0059).
var ghCLIProbe = func() (state, login string) {
	if _, err := exec.LookPath("gh"); err != nil {
		return "missing", ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "api", "user", "--jq", ".login")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "GH_TOKEN=") || strings.HasPrefix(e, "GITHUB_TOKEN=")
	})
	out, err := cmd.Output()
	if err != nil {
		return "signed_out", ""
	}
	return "ok", strings.TrimSpace(string(out))
}

type ghTokenRow struct {
	Owner   string `json:"owner"`
	Storage string `json:"storage"` // encrypted: bin/gh-tokens; file: a line of the map file
	OK      bool   `json:"ok"`
}

func (d *dash) ghTokensScript(stdin string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(d.root, "bin", "gh-tokens"), args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}

// ghTokensAPI: GET lists the owners that have a token of their own; PUT {owner, token} stores one
// after GitHub has accepted it; DELETE ?owner= forgets it.
func (d *dash) ghTokensAPI(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		out, err := d.ghTokensScript("", "list")
		if err != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": "cannot list the tokens"})
			return
		}
		rows := []ghTokenRow{}
		for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
			if f := strings.Split(line, "\t"); len(f) == 3 {
				rows = append(rows, ghTokenRow{Owner: f[0], Storage: f[1], OK: f[2] == "ok"})
			}
		}
		mode := "invalid" // bin/gh-mode refuses a value that is neither service nor human
		if m, err := exec.Command(filepath.Join(d.root, "bin", "gh-mode")).Output(); err == nil {
			mode = strings.TrimSpace(string(m))
		}
		resp := map[string]any{"mode": mode, "tokens": rows}
		if mode == "human" {
			state, login := ghCLIProbe()
			resp["gh"] = map[string]string{"state": state, "login": login}
		}
		writeJSON(w, resp)
	case http.MethodPut:
		var in struct {
			Owner string `json:"owner"`
			Token string `json:"token"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in) != nil || !ghOwnerRE.MatchString(in.Owner) {
			writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "owner is a GitHub user or organization name"})
			return
		}
		auditTarget(r, in.Owner)
		in.Token = strings.TrimSpace(in.Token)
		if in.Token == "" || len(in.Token) > 4096 || strings.ContainsAny(in.Token, " \t\r\n") {
			writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "the token is one word, up to 4096 characters"})
			return
		}
		login, err := verifyGitHubToken(in.Token)
		if err != nil {
			status := http.StatusUnprocessableEntity
			if errors.Is(err, errGitHubUnreachable) {
				status = http.StatusBadGateway
			}
			writeJSONStatus(w, status, map[string]string{"error": err.Error()})
			return
		}
		if _, err := d.ghTokensScript(in.Token, "set", in.Owner); err != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": "cannot encrypt the token on this machine"})
			return
		}
		writeJSON(w, map[string]string{"owner": in.Owner, "login": login})
	case http.MethodDelete:
		owner := r.URL.Query().Get("owner")
		if !ghOwnerRE.MatchString(owner) {
			writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "owner is required"})
			return
		}
		auditTarget(r, owner)
		if _, err := d.ghTokensScript("", "remove", owner); err != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": "cannot remove the token"})
			return
		}
		writeJSON(w, map[string]string{"owner": owner})
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
