package repos

import "strings"

// PreferredAgents is the agent CLI the owner of this repos.yaml chose for a repository, for a worker that
// must fill an open `provider: any` (ADR 0063). It returns, in order, the repository's own resolved choice
// and then `defaults.provider`, keeping only a concrete agent (claude or opencode), and says where each
// came from. A file that cannot be read or resolved gives an error and no preference: the caller falls back.
func PreferredAgents(path, repo string) ([]Preference, error) {
	doc, err := Load(path)
	if err != nil {
		return nil, err
	}
	all, err := Resolve(doc)
	if err != nil {
		return nil, err
	}
	var out []Preference
	add := func(v any, source string) {
		if name, _ := v.(string); name == "claude" || name == "opencode" {
			out = append(out, Preference{Agent: name, Source: source})
		}
	}
	for _, r := range all {
		if strings.EqualFold(r.Name, repo) {
			v, _ := r.Value("provider")
			add(v, path+": "+r.Name)
		}
	}
	add(doc.Defaults["provider"], path+": defaults.provider")
	return out, nil
}

// Preference is one agent the owner chose and the line of the file that said so.
type Preference struct{ Agent, Source string }
