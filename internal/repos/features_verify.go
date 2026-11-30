package repos

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func init() { Register(verify{}) }

const (
	defaultVerifyCommand = ".dots/verify"
	defaultVerifyTimeout = 900
	minVerifyTimeout     = 30
	maxVerifyTimeout     = 3600
)

// verify makes the dot try a fix before a person reads it (docs/verify.md): after the agent edits the checkout,
// bin/verify-run runs the repository's own script, committed at its base, on the patched tree. The script runs the
// repository's tests, and may start its stack and drive a browser; its result goes into the pull request text and the
// answer. Opt-in; with no key nothing runs and no generated file changes. It never blocks a run.
type verify struct{}

func (verify) Key() string { return "verify" }
func (verify) Doc() string {
	return "try every fix before a person reads it: `true`, or {command: .dots/verify, timeout: seconds (30 to 3600, default 900)}; bin/verify-run runs the repository's own script, committed at its base, on the patched tree (its tests, a stack, a browser) and the result goes into the pull request text; the agent is asked for a test in tests/ and for browser checks; it never blocks a run (docs/verify.md)"
}

func (verify) Check(v any) error {
	switch x := v.(type) {
	case bool:
		if !x {
			return errors.New("use `true`, a block, or leave the key out")
		}
		return nil
	case map[string]any:
		for k, val := range x {
			switch k {
			case "command":
				s, ok := val.(string)
				if !ok || s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\n") {
					return errors.New("command must be a path inside the repository, with no spaces, no `..`, not absolute")
				}
			case "timeout":
				n, ok := asInt(val)
				if !ok || n < minVerifyTimeout || n > maxVerifyTimeout {
					return fmt.Errorf("timeout must be a number of seconds from %d to %d", minVerifyTimeout, maxVerifyTimeout)
				}
			default:
				return fmt.Errorf("unknown key %q: command or timeout", k)
			}
		}
		return nil
	}
	return errors.New("must be `true` or a block with command and timeout")
}

func (verify) Emit(*Resolved, *Output) error { return nil }

// Modify hands the rules a `verify` input: the block as compact JSON with its defaults filled, in base64 so that
// nothing in it can break the shell line it lands in. A workflow that does not declare the input ignores it (ADR 0033).
func (verify) Modify(r *Resolved, out *Output, from int) error {
	val := verifyInput(r)
	if val == "" {
		return nil
	}
	for i := from; i < len(out.Rules); i++ {
		if out.Rules[i].Inputs == nil {
			out.Rules[i].Inputs = map[string]string{}
		}
		out.Rules[i].Inputs["verify"] = val
	}
	return nil
}

func verifyInput(r *Resolved) string {
	cfg := map[string]any{"command": defaultVerifyCommand, "timeout": defaultVerifyTimeout}
	switch x := r.Values["verify"].(type) {
	case bool:
		if !x {
			return ""
		}
	case map[string]any:
		for k, v := range x {
			if k == "timeout" {
				n, _ := asInt(v)
				cfg[k] = n
			} else {
				cfg[k] = v
			}
		}
	default:
		return ""
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(raw)
}
