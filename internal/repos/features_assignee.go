package repos

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func init() {
	Register(assigneeFeature{key: "assignee"})
	Register(assigneeFeature{key: "assignees"})
}

// assigneeFeature names the GitHub login whose worker may claim this repository's jobs.
// `assignee` holds one login; `assignees` holds a list. With neither, any worker whose
// token lists the repository may claim it.
type assigneeFeature struct {
	base
	key string
}

func (a assigneeFeature) Key() string { return a.key }

func (a assigneeFeature) Doc() string {
	if a.key == "assignee" {
		return "GitHub login whose worker may claim this repository's jobs; absent: any worker whose token lists it"
	}
	return "list of GitHub logins whose workers may claim this repository's jobs (the list form of assignee)"
}

func (a assigneeFeature) Check(v any) error {
	_, err := assigneeLogins(v, a.key)
	return err
}

func (assigneeFeature) Emit(*Resolved, *Output) error { return nil }

func assigneeLogins(v any, key string) ([]string, error) {
	var raw []any
	switch x := v.(type) {
	case string:
		if key == "assignees" {
			return nil, errors.New("must be a list of logins")
		}
		raw = []any{x}
	case []any:
		raw = x
	default:
		return nil, fmt.Errorf("must be a login or a list of logins")
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		login, ok := item.(string)
		if !ok {
			return nil, errors.New("must be a login or a list of logins")
		}
		login = strings.TrimSpace(login)
		if !loginRE.MatchString(login) {
			return nil, fmt.Errorf("%q is not a GitHub login", login)
		}
		if !slices.ContainsFunc(out, func(s string) bool { return strings.EqualFold(s, login) }) {
			out = append(out, login)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("must name at least one login")
	}
	return out, nil
}

// ValidLogin says whether s is a GitHub login.
func ValidLogin(s string) bool { return loginRE.MatchString(s) }

// AssignedLogins returns the logins whose workers may claim jobs of repo, read from a
// repos.yaml file. No key returns nil, nil.
func AssignedLogins(path, repo string) ([]string, error) {
	doc, err := Load(path)
	if err != nil {
		return nil, err
	}
	resolved, err := Resolve(doc)
	if err != nil {
		return nil, err
	}
	for _, r := range resolved {
		if !strings.EqualFold(r.Name, repo) {
			continue
		}
		var out []string
		for _, key := range []string{"assignee", "assignees"} {
			v, ok := r.Values[key]
			if !ok {
				continue
			}
			list, err := assigneeLogins(v, key)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", r.Name, key, err)
			}
			for _, login := range list {
				if !slices.ContainsFunc(out, func(s string) bool { return strings.EqualFold(s, login) }) {
					out = append(out, login)
				}
			}
		}
		return out, nil
	}
	return nil, nil
}
