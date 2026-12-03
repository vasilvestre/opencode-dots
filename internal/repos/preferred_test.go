package repos

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreferredAgentsOwnChoiceThenDefaultAndNeverAny(t *testing.T) {
	path := filepath.Join(t.TempDir(), "repos.yaml")
	os.WriteFile(path, []byte(`version: 1
defaults: {provider: claude}
repos:
  acme/webapp: {review: true, provider: opencode}
  acme/open: {review: true, provider: any, executor: queue}
`), 0o600)
	cases := map[string][]string{
		"ACME/webapp": {"opencode", "claude"}, // its own, then the default
		"acme/open":   {"claude"},             // any is no preference
		"acme/other":  {"claude"},             // not listed: the default
	}
	for repo, want := range cases {
		got, err := PreferredAgents(path, repo)
		if err != nil || len(got) != len(want) {
			t.Fatalf("%s: %v %v", repo, got, err)
		}
		for i, p := range got {
			if p.Agent != want[i] {
				t.Errorf("%s: %v, want %v", repo, got, want)
			}
		}
	}
	if _, err := PreferredAgents(filepath.Join(t.TempDir(), "none.yaml"), "a/b"); err == nil {
		t.Error("a missing file must be an error, so the caller can say it fell back")
	}
}
