package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testSecret = "test-secret"

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func deliver(t *testing.T, w *webhookReceiver, event, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/github/webhook", strings.NewReader(body))
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))
	rec := httptest.NewRecorder()
	w.handler().ServeHTTP(rec, req)
	return rec.Code
}

func receiver(nudges *atomic.Int32) *webhookReceiver {
	return newWebhookReceiver([]byte(testSecret), webhookDebounce, func() { nudges.Add(1) })
}

func TestWebhookVerifiesTheSignature(t *testing.T) {
	var nudges atomic.Int32
	w := receiver(&nudges)
	body := `{"action":"opened"}`
	for name, header := range map[string]string{
		"missing":      "",
		"wrong scheme": "sha1=" + sign(testSecret, body),
		"bad hex":      "sha256=not-hex",
		"wrong secret": sign("other-secret", body),
		"tampered":     sign(testSecret, body+" "),
	} {
		req := httptest.NewRequest(http.MethodPost, "/github/webhook", strings.NewReader(body))
		req.Header.Set("X-GitHub-Event", "pull_request")
		if header != "" {
			req.Header.Set("X-Hub-Signature-256", header)
		}
		rec := httptest.NewRecorder()
		w.handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: code = %d, want 401", name, rec.Code)
		}
	}
	if nudges.Load() != 0 {
		t.Fatalf("a refused delivery nudged the watcher %d times", nudges.Load())
	}
	if code := deliver(t, w, "pull_request", body); code != http.StatusAccepted || nudges.Load() != 1 {
		t.Fatalf("valid delivery: code=%d nudges=%d, want 202 and 1", code, nudges.Load())
	}
}

func TestWebhookNudgesOnlyForEventsThatChangeTheWatch(t *testing.T) {
	cases := []struct {
		event, body string
		want        int
	}{
		{"ping", `{"zen":"hi"}`, http.StatusOK},
		{"star", `{"action":"created"}`, http.StatusOK},
		{"pull_request", `{"action":"closed"}`, http.StatusOK},
		{"pull_request", `{"action":"labeled"}`, http.StatusOK},
		{"pull_request", `{"action":"opened"}`, http.StatusAccepted},
		{"pull_request", `{"action":"synchronize"}`, http.StatusAccepted},
		{"pull_request", `{"action":"ready_for_review"}`, http.StatusAccepted},
		{"pull_request_review", `{"action":"submitted"}`, http.StatusAccepted},
		{"pull_request_review_comment", `{"action":"created"}`, http.StatusAccepted},
		{"issue_comment", `{"action":"created"}`, http.StatusAccepted},
		{"issues", `{"action":"opened"}`, http.StatusAccepted},
		{"issues", `{"action":"labeled"}`, http.StatusAccepted},
		{"check_run", `{"action":"created","check_run":{"conclusion":null}}`, http.StatusOK},
		{"check_run", `{"action":"completed","check_run":{"conclusion":"success"}}`, http.StatusOK},
		{"check_run", `{"action":"completed","check_run":{"conclusion":"failure"}}`, http.StatusAccepted},
		{"check_suite", `{"action":"completed","check_suite":{"conclusion":"timed_out"}}`, http.StatusAccepted},
		{"status", `{"state":"pending"}`, http.StatusOK},
		{"status", `{"state":"failure"}`, http.StatusAccepted},
		{"push", `{"ref":"refs/tags/v1","repository":{"default_branch":"main"}}`, http.StatusOK},
		{"push", `{"ref":"refs/heads/feature","repository":{"default_branch":"main"}}`, http.StatusOK},
		{"push", `{"ref":"refs/heads/main","repository":{"default_branch":"main"}}`, http.StatusAccepted},
		{"push", `{"ref":"refs/heads/main","repository":{}}`, http.StatusAccepted},
	}
	for _, c := range cases {
		var nudges atomic.Int32
		code := deliver(t, receiver(&nudges), c.event, c.body)
		if code != c.want {
			t.Errorf("%s %s: code = %d, want %d", c.event, c.body, code, c.want)
		}
		want := int32(0)
		if c.want == http.StatusAccepted {
			want = 1
		}
		if nudges.Load() != want {
			t.Errorf("%s %s: nudges = %d, want %d", c.event, c.body, nudges.Load(), want)
		}
	}
}

func TestWebhookDebouncesBursts(t *testing.T) {
	var nudges atomic.Int32
	w := receiver(&nudges)
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	body := `{"action":"opened"}`
	if code := deliver(t, w, "pull_request", body); code != http.StatusAccepted || nudges.Load() != 1 {
		t.Fatalf("first delivery: code=%d nudges=%d", code, nudges.Load())
	}
	if code := deliver(t, w, "pull_request", `{"action":"synchronize"}`); code != http.StatusOK || nudges.Load() != 1 {
		t.Fatalf("delivery within the window: code=%d nudges=%d", code, nudges.Load())
	}
	now = now.Add(webhookDebounce - time.Second)
	if code := deliver(t, w, "pull_request", body); code != http.StatusOK || nudges.Load() != 1 {
		t.Fatalf("delivery just inside the window: code=%d nudges=%d", code, nudges.Load())
	}
	now = now.Add(2 * time.Second)
	if code := deliver(t, w, "pull_request", body); code != http.StatusAccepted || nudges.Load() != 2 {
		t.Fatalf("delivery after the window: code=%d nudges=%d", code, nudges.Load())
	}
}

func TestWebhookListenerServesOnlyTheDeliveryRoute(t *testing.T) {
	var nudges atomic.Int32
	w := receiver(&nudges)
	h := w.handler()
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/github/webhook", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/home", http.StatusNotFound},
		{http.MethodPost, "/api/save", http.StatusNotFound},
		{http.MethodPost, "/github/webhook/extra", http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
}

func TestCheckAddr(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:8097": true,
		"[::1]:8097":     true,
		"0.0.0.0:8097":   false,
		"localhost:8097": false,
		"8097":           false,
		"127.0.0.1":      false,
		"":               false,
	} {
		if err := checkAddr(addr); (err == nil) != ok {
			t.Errorf("checkAddr(%q) = %v, want ok=%v", addr, err, ok)
		}
	}
}
