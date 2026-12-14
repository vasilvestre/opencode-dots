package repos

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const delegatesDoc = `version: 1
settings:
  delegates: [acme-dev, dots-bot]
repos:
  acme/app:
    review: true
    reply: true
`

// builtRules is the part of a generated awf-gh.yaml a settings key can reach.
type builtRules struct {
	Repos []struct {
		Workflow    string            `yaml:"workflow"`
		On          []string          `yaml:"on"`
		OnlyAuthors []string          `yaml:"only_authors"`
		Inputs      map[string]string `yaml:"inputs"`
	} `yaml:"repos"`
}

func buildAwfGh(t *testing.T, src string) (builtRules, string) {
	t.Helper()
	files, err := Build([]byte(src), t.TempDir(), Settings{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(files[FileAwfGh])
	var f builtRules
	if err := yaml.Unmarshal(files[FileAwfGh], &f); err != nil {
		t.Fatal(err)
	}
	return f, text
}

func TestDelegatesReachReviewPrOnly(t *testing.T) {
	f, _ := buildAwfGh(t, delegatesDoc)
	if len(f.Repos) == 0 {
		t.Fatal("the generator wrote no rule")
	}
	reviewed := false
	for _, r := range f.Repos {
		got, has := r.Inputs["delegates"]
		if r.Workflow == "review-pr" {
			reviewed = true
			if got != "acme-dev,dots-bot" {
				t.Fatalf("review-pr delegates = %q, want acme-dev,dots-bot", got)
			}
			continue
		}
		if has {
			t.Fatalf("%s got a delegates input: %q", r.Workflow, got)
		}
	}
	if !reviewed {
		t.Fatal("no review-pr rule was generated")
	}
}

func TestNoDelegatesLeavesTheWatcherFileAsBefore(t *testing.T) {
	_, text := buildAwfGh(t, strings.Replace(delegatesDoc, "settings:\n  delegates: [acme-dev, dots-bot]\n", "", 1))
	if strings.Contains(text, "delegates") || strings.Contains(text, "command") {
		t.Fatalf("a repository with no delegates must not get the input or the command rule:\n%s", text)
	}
}

func TestDelegatesAddTheCommandRule(t *testing.T) {
	f, _ := buildAwfGh(t, delegatesDoc)
	found := false
	for _, r := range f.Repos {
		if r.Workflow != "review-pr" || !slices.Contains(r.On, "command") {
			continue
		}
		found = true
		if got := strings.Join(r.OnlyAuthors, ","); got != "acme-dev,dots-bot" {
			t.Fatalf("command rule only_authors = %q, want acme-dev,dots-bot", got)
		}
		if got := r.Inputs["delegates"]; got != "acme-dev,dots-bot" {
			t.Fatalf("command rule delegates input = %q, want acme-dev,dots-bot", got)
		}
	}
	if !found {
		t.Fatal("no command rule starts a review from a /dots take")
	}
}

func TestDelegatesMustBeLogins(t *testing.T) {
	for _, bad := range []string{"", "with space", "-lead", "trail-", "a,b"} {
		src := "version: 1\nsettings:\n  delegates: [\"" + bad + "\"]\nrepos:\n  acme/app:\n    review: true\n"
		if _, err := Build([]byte(src), t.TempDir(), Settings{}); err == nil || !strings.Contains(err.Error(), "not a GitHub login") {
			t.Fatalf("delegates %q: error = %v, want a refusal", bad, err)
		}
	}
}
