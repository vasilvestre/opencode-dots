package repos

import "errors"

// FileRebase is the file bin/rebase-conflicts reads: the repositories whose conflicting pull requests are rebased.
const FileRebase = "rebase.list"

func init() { Register(rebaseFeature{}) }

type rebaseFeature struct{ base }

func (rebaseFeature) Key() string { return "rebase" }
func (rebaseFeature) Doc() string {
	return "rebase-pr on my own pull requests that conflict with their base (bin/rebase-conflicts): true (rebase.list)"
}

func (rebaseFeature) Check(v any) error {
	if m, ok := v.(map[string]any); !ok || len(m) > 0 {
		return errors.New("must be true")
	}
	return nil
}

func (rebaseFeature) Emit(r *Resolved, out *Output) error {
	out.Files[FileRebase] = append(out.Files[FileRebase], r.Name)
	return nil
}
