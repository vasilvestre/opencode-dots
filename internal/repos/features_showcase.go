package repos

import (
	"errors"
	"fmt"
)

func init() { Register(showcase{}) }

type showcase struct{ base }

func (showcase) Key() string { return "showcase" }
func (showcase) Doc() string {
	return "showcase-repo on every default-branch push (awf-gh): true or {scope: <pack>} (pack scope, default local)"
}

func (showcase) Check(v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return errors.New("must be true or a block")
	}
	for key, value := range m {
		if key != "scope" {
			return fmt.Errorf("unknown option %q (want scope)", key)
		}
		scope, isString := value.(string)
		if !isString || scope == "" {
			return errors.New("scope must be a non-empty string")
		}
	}
	return nil
}

func (showcase) Emit(r *Resolved, out *Output) error {
	scope, _ := r.Values["showcase"].(map[string]any)["scope"].(string)
	out.Rules = append(out.Rules, Rule{
		Repo:     r.Name,
		Workflow: "showcase-repo",
		Scope:    scope,
		On:       []string{"push"},
	})
	return nil
}
