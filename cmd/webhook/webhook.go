package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// GitHub caps a delivery payload at 25 MB. A longer body is refused before it is read into memory.
const webhookBodyLimit = 25 << 20

// webhookDebounce is the least time between two watcher passes; each pass lists every watched repository.
const webhookDebounce = 30 * time.Second

// webhookReadTimeout bounds how long a delivery may take to arrive.
const webhookReadTimeout = 30 * time.Second

// webhookReceiver verifies GitHub webhook deliveries and nudges the watcher. Polling remains the
// safety net: GitHub does not retry a delivery, and the watcher's seen keys prevent a delivery
// and a pass from dispatching the same event twice.
type webhookReceiver struct {
	secret   []byte
	debounce time.Duration
	now      func() time.Time
	nudge    func() // starts one watcher pass; must return without waiting for it
	mu       sync.Mutex
	last     time.Time
}

func newWebhookReceiver(secret []byte, debounce time.Duration, nudge func()) *webhookReceiver {
	return &webhookReceiver{secret: secret, debounce: debounce, now: time.Now, nudge: nudge}
}

// handler is the mux of the webhook listener: the delivery route and nothing else.
func (w *webhookReceiver) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /github/webhook", w.receive)
	return mux
}

// receive checks the signature before reading anything from the payload. A delivery that does
// not change what the watcher would dispatch is acknowledged without a pass.
func (w *webhookReceiver) receive(rw http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(rw).SetReadDeadline(w.now().Add(webhookReadTimeout))
	body, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, webhookBodyLimit))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSONStatus(rw, http.StatusRequestEntityTooLarge, map[string]string{"error": "webhook body too large"})
			return
		}
		writeJSONStatus(rw, http.StatusBadRequest, map[string]string{"error": "cannot read the body"})
		return
	}
	if !w.signed(body, r.Header.Get("X-Hub-Signature-256")) {
		writeJSONStatus(rw, http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
		return
	}
	event := r.Header.Get("X-GitHub-Event")
	if event == "ping" {
		writeJSONStatus(rw, http.StatusOK, map[string]string{"ok": "pong"})
		return
	}
	if !nudgeEvent(event, body) || !w.due() {
		writeJSONStatus(rw, http.StatusOK, map[string]string{"ok": "ignored"})
		return
	}
	log.Printf("webhook: %s nudges the watcher", event)
	w.nudge()
	writeJSONStatus(rw, http.StatusAccepted, map[string]string{"ok": "nudged"})
}

// signed checks X-Hub-Signature-256: sha256=HMAC-SHA256(secret, raw body), compared in constant
// time. A receiver without a secret refuses every delivery.
func (w *webhookReceiver) signed(body []byte, header string) bool {
	if len(w.secret) == 0 || !strings.HasPrefix(header, "sha256=") {
		return false
	}
	sig, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil || len(sig) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, w.secret)
	mac.Write(body)
	return hmac.Equal(sig, mac.Sum(nil))
}

// due reports whether a watcher pass may start now: one per debounce window, however many
// deliveries arrive for the same action.
func (w *webhookReceiver) due() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	if !w.last.IsZero() && now.Sub(w.last) < w.debounce {
		return false
	}
	w.last = now
	return true
}

// webhookActions are the events and actions that can change what the watcher would dispatch. A
// starred repository, a closed pull request or an edited title changes none of it.
var webhookActions = map[string]map[string]bool{
	"pull_request":                {"opened": true, "reopened": true, "synchronize": true, "ready_for_review": true},
	"pull_request_review":         {"submitted": true, "edited": true},
	"pull_request_review_comment": {"created": true, "edited": true},
	"issue_comment":               {"created": true, "edited": true},
	"issues":                      {"opened": true, "reopened": true, "labeled": true},
}

// nudgeEvent reports whether a delivery may change the watcher's next pass. It reads only the
// action, the push ref, the check conclusion and the default branch; the payload is never
// interpreted beyond those fields.
func nudgeEvent(event string, body []byte) bool {
	var p struct {
		Action     string `json:"action"`
		Ref        string `json:"ref"`
		State      string `json:"state"`
		Repository struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repository"`
		CheckRun struct {
			Conclusion string `json:"conclusion"`
		} `json:"check_run"`
		CheckSuite struct {
			Conclusion string `json:"conclusion"`
		} `json:"check_suite"`
	}
	if json.Unmarshal(body, &p) != nil {
		return false
	}
	switch event {
	case "push":
		if p.Ref == "" || !strings.HasPrefix(p.Ref, "refs/heads/") {
			return false
		}
		return p.Repository.DefaultBranch == "" || p.Ref == "refs/heads/"+p.Repository.DefaultBranch
	case "status":
		return p.State == "failure" || p.State == "error"
	case "check_run":
		return p.Action == "completed" && failingConclusion(p.CheckRun.Conclusion)
	case "check_suite":
		return p.Action == "completed" && failingConclusion(p.CheckSuite.Conclusion)
	}
	actions, ok := webhookActions[event]
	return ok && actions[p.Action]
}

func failingConclusion(c string) bool {
	switch strings.ToUpper(c) {
	case "FAILURE", "TIMED_OUT", "CANCELLED":
		return true
	}
	return false
}
