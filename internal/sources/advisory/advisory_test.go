package advisory

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParse(t *testing.T) {
	a := Adapter{Repo: "acme/app"}
	envs, err := a.Parse(fixture(t, "audit.json"))
	if err != nil {
		t.Fatal(err) // the PKSA-3333 entry has a CVE, so nothing is left out
	}
	if len(envs) != 2 {
		t.Fatalf("got %d envelopes, want 2", len(envs))
	}
	byRef := map[string]Payload{}
	for _, e := range envs {
		if err := e.Validate(); err != nil {
			t.Error(err)
		}
		var p Payload
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			t.Fatal(err)
		}
		byRef[e.Ref] = p
	}
	g := byRef["advisory:GHSA-cfgh-2345-wxvr@acme/app"]
	if g.Severity != "critical" || len(g.Packages) != 2 {
		t.Errorf("merged advisory = %+v", g)
	}
	if want := []string{"CVE-2023-22222", "CVE-2024-11111"}; !reflect.DeepEqual(g.CVEs, want) {
		t.Errorf("cves = %v", g.CVEs)
	}
	if want := []string{"1.4.2", "2.1.1"}; !reflect.DeepEqual(g.Packages[1].FixedIn, want) {
		t.Errorf("fixed_in = %v", g.Packages[1].FixedIn)
	}
	c := byRef["advisory:CVE-2022-33333@acme/app"]
	if c.Severity != "unknown" || c.Packages[0].Name != "acme/cache" {
		t.Errorf("cve-only advisory = %+v", c)
	}
	for _, e := range envs {
		if e.Ref == "advisory:GHSA-cfgh-2345-wxvr@acme/app" && !e.Time.Equal(time.Date(2023, 5, 2, 8, 30, 0, 0, time.UTC)) {
			t.Errorf("time = %v, want the earliest report", e.Time)
		}
	}
}

// Packagist names a source file after the advisory path. The id is still structured.
func TestAGitHubIDInsideAPathIsFound(t *testing.T) {
	a := Adapter{Repo: "acme/app"}
	raw := []byte(`{"advisories":{"acme/http":[{"advisoryId":"PKSA-17pz-5sr9-gx5v","packageName":"acme/http","affectedVersions":">=1.0.0,<1.4.2","title":"t","cve":null,"link":"https://github.com/acme/http/security/advisories/GHSA-69fx-fc4h-wm83","sources":[{"name":"FriendsOfPHP/security-advisories","remoteId":"acme/http/GHSA-69fx-fc4h-wm83.yaml"}],"severity":null}]}}`)
	envs, err := a.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(envs) != 1 || envs[0].Ref != "advisory:GHSA-69fx-fc4h-wm83@acme/app" {
		t.Fatalf("envelopes = %+v", envs)
	}
}

// The title is hostile text: it is carried as data and never read for a reference.
func TestTitleIsData(t *testing.T) {
	envs, _ := Adapter{Repo: "acme/app"}.Parse(fixture(t, "audit.json"))
	for _, e := range envs {
		if e.Ref != "advisory:GHSA-cfgh-2345-wxvr@acme/app" && e.Ref != "advisory:CVE-2022-33333@acme/app" {
			t.Errorf("unexpected ref %s", e.Ref)
		}
	}
}

func TestRepeatedPollSameKeys(t *testing.T) {
	a := Adapter{Now: func() time.Time { return time.Unix(1, 0) }}
	x, _ := a.Parse(fixture(t, "audit.json"))
	y, _ := Adapter{Now: func() time.Time { return time.Unix(99, 0) }}.Parse(fixture(t, "audit.json"))
	for i := range x {
		if x[i].Key != y[i].Key {
			t.Errorf("key changed between polls: %s", x[i].Ref)
		}
	}
}

func TestEmpty(t *testing.T) {
	envs, err := Adapter{Repo: "acme/app"}.Parse(fixture(t, "empty.json"))
	if err != nil || len(envs) != 0 {
		t.Errorf("got %v, %v", envs, err)
	}
}

func TestNoUsableID(t *testing.T) {
	envs, err := Adapter{Repo: "acme/app"}.Parse(fixture(t, "noid.json"))
	if err == nil || len(envs) != 0 {
		t.Errorf("got %v, %v", envs, err)
	}
}

func TestNotJSON(t *testing.T) {
	if _, err := (Adapter{Repo: "acme/app"}).Parse([]byte("Found 1 advisory")); err == nil {
		t.Error("plain text accepted")
	}
}

func TestRepoScopesTheReference(t *testing.T) {
	a, err := Adapter{Repo: "acme/app"}.Parse(fixture(t, "audit.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Adapter{Repo: "acme/other"}.Parse(fixture(t, "audit.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range a {
		if a[i].Ref == b[i].Ref || a[i].Key == b[i].Key {
			t.Errorf("same reference or key in two repositories: %s", a[i].Ref)
		}
		if err := b[i].Validate(); err != nil {
			t.Error(err)
		}
	}
}

func TestRepoIsRequired(t *testing.T) {
	for _, r := range []string{"", "acme", "acme/a b", "a@b/c"} {
		if _, err := (Adapter{Repo: r}).Parse(fixture(t, "audit.json")); err == nil {
			t.Errorf("Repo %q accepted", r)
		}
	}
}
