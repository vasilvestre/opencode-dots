package repos

import (
	"errors"
	"fmt"
)

func init() { Register(showcase{}) }

type showcase struct{ base }

func (showcase) Key() string { return "showcase" }
func (showcase) Doc() string {
	return "showcase-repo on every default-branch push (awf-gh): true or {scope: <pack>, agent: true} (pack scope, default local; agent adds an agent step for README content)"
}

func (showcase) Check(v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return errors.New("must be true or a block")
	}
	for key, value := range m {
		switch key {
		case "scope":
			scope, isString := value.(string)
			if !isString || scope == "" {
				return errors.New("scope must be a non-empty string")
			}
		case "agent":
			if _, isBool := value.(bool); !isBool {
				return errors.New("agent must be true or false")
			}
		default:
			return fmt.Errorf("unknown option %q (want scope, agent)", key)
		}
	}
	return nil
}

func (showcase) Emit(r *Resolved, out *Output) error {
	m, _ := r.Values["showcase"].(map[string]any)
	scope, _ := m["scope"].(string)
	rule := Rule{
		Repo:     r.Name,
		Workflow: "showcase-repo",
		Scope:    scope,
		On:       []string{"push"},
	}
	if agent, _ := m["agent"].(bool); agent {
		rule.Inputs = map[string]string{"agent": "on"}
	}
	out.Rules = append(out.Rules, rule)
	return nil
}
