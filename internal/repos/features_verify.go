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
	defaultVerifyRounds  = 3
	maxVerifyRounds      = 5
)

// verify makes the dot try a fix before a person reads it (docs/verify.md): after the agent edits the checkout,
// bin/verify-run runs the repository's own script, committed at its base or kept outside it, on the patched tree. The
// script runs the repository's tests, and may start its stack and drive a browser; its result goes into the pull
// request text and the answer. Opt-in; with no key nothing runs and no generated file changes. It never blocks a run.
type verify struct{}

func (verify) Key() string { return "verify" }
func (verify) Doc() string {
	return "try every fix before a person reads it: `true`, or {command: .dots/verify, timeout: seconds (30 to 3600, default 900), rounds: attempts in all (1 to 5, default 3), unchanged: also verify a ticket that changes no file (default false)}; bin/verify-run runs the repository's own script on the patched tree (its tests, a stack, a browser), read from the repository's HEAD, or from an absolute or ~-prefixed path for a script the project does not carry, and the result goes into the pull request text; the agent is asked for a test in tests/ and for browser checks; a failed verification sends the agent back to its own edits with the report, up to `rounds` attempts, and it never blocks the run (docs/verify.md)"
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
				if !ok || s == "" || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\n") {
					return errors.New("command must be a path with no spaces and no `..`: inside the repository (read from HEAD), or absolute or ~-prefixed for a script the project does not carry")
				}
			case "timeout":
				n, ok := asInt(val)
				if !ok || n < minVerifyTimeout || n > maxVerifyTimeout {
					return fmt.Errorf("timeout must be a number of seconds from %d to %d", minVerifyTimeout, maxVerifyTimeout)
				}
			case "rounds":
				n, ok := asInt(val)
				if !ok || n < 1 || n > maxVerifyRounds {
					return fmt.Errorf("rounds must be a number from 1 to %d", maxVerifyRounds)
				}
			case "unchanged":
				if _, ok := val.(bool); !ok {
					return errors.New("unchanged must be true or false")
				}
			default:
				return fmt.Errorf("unknown key %q: command, timeout, rounds or unchanged", k)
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
	cfg := map[string]any{"command": defaultVerifyCommand, "timeout": defaultVerifyTimeout, "rounds": defaultVerifyRounds}
	switch x := r.Values["verify"].(type) {
	case bool:
		if !x {
			return ""
		}
	case map[string]any:
		for k, v := range x {
			if k == "timeout" || k == "rounds" {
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
