package repos

import (
	"strings"
	"testing"
)

func TestClassifyValues(t *testing.T) {
	for _, c := range []struct{ block, want string }{
		{"classify: on", ""},
		{"classify: off", ""},
		{"classify: maybe", "must be on or off"},
		{"classify: true", "must be on or off"},
		{"classify: off\n    trust: client", "refused on a client"},
		{"classify: off\n    trust: strict", "refused on a strict"},
	} {
		_, err := identityGen(t, "version: 1\nrepos:\n  acme/app:\n    review: true\n    "+c.block+"\n")
		if c.want == "" && err != nil {
			t.Fatalf("%s: %v", c.block, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Fatalf("%s: error = %v, want %q", c.block, err, c.want)
		}
	}
}

func TestClassifyReachesTheRulesOnlyWhenSet(t *testing.T) {
	out, err := identityGen(t, "version: 1\nrepos:\n  acme/app:\n    review: true\n    classify: off\n  acme/other:\n    review: true\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range out.Rules {
		got, ok := r.Inputs["classify"]
		if r.Repo == "acme/app" && got != "off" || r.Repo == "acme/other" && ok {
			t.Fatalf("%s: classify = %q, set = %v", r.Repo, got, ok)
		}
	}
}
