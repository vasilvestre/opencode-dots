package repos

import (
	"encoding/base64"
	"testing"
)

func TestVerifyKeyChecks(t *testing.T) {
	cases := []struct {
		name string
		v    any
		ok   bool
	}{
		{"true", true, true},
		{"false", false, false},
		{"empty block", map[string]any{}, true},
		{"command and timeout", map[string]any{"command": "ci/verify.sh", "timeout": 1200}, true},
		{"absolute command", map[string]any{"command": "/home/me/dots/deploy/verify/acme__web/verify"}, true},
		{"home command", map[string]any{"command": "~/dots/deploy/verify/acme__web/verify"}, true},
		{"command leaving the repository", map[string]any{"command": "../x"}, false},
		{"command with a space", map[string]any{"command": "my verify"}, false},
		{"rounds in range", map[string]any{"rounds": 2}, true},
		{"rounds 0", map[string]any{"rounds": 0}, false},
		{"rounds too many", map[string]any{"rounds": 9}, false},
		{"unchanged on", map[string]any{"unchanged": true}, true},
		{"unchanged off", map[string]any{"unchanged": false}, true},
		{"unchanged not a bool", map[string]any{"unchanged": "yes"}, false},
		{"timeout too short", map[string]any{"timeout": 5}, false},
		{"timeout too long", map[string]any{"timeout": 9999}, false},
		{"unknown key", map[string]any{"network": "on"}, false},
		{"a string", "yes", false},
	}
	for _, c := range cases {
		if err := (verify{}).Check(c.v); (err == nil) != c.ok {
			t.Errorf("%s: got %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestVerifyInputDefaultsAndBlock(t *testing.T) {
	dec := func(s string) string {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatalf("not base64: %v", err)
		}
		return string(b)
	}
	if got := dec(verifyInput(&Resolved{Values: map[string]any{"verify": true}})); got != `{"command":".dots/verify","rounds":3,"timeout":900}` {
		t.Errorf("true: %s", got)
	}
	if got := dec(verifyInput(&Resolved{Values: map[string]any{"verify": map[string]any{"timeout": 1200}}})); got != `{"command":".dots/verify","rounds":3,"timeout":1200}` {
		t.Errorf("block: %s", got)
	}
	if got := verifyInput(&Resolved{Values: map[string]any{}}); got != "" {
		t.Errorf("no key must give no input, got %q", got)
	}
}
