package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A token is written from the dashboard and never read back: not in an answer, not in the audit, not on
// the disk in the clear, and only the owner may write it.
func TestGitHubTokensAreWriteOnly(t *testing.T) {
	r := newRig(t)
	r.d.root, _ = filepath.Abs("../..")
	dir := t.TempDir()
	creds := filepath.Join(dir, "creds")
	// a stand-in for systemd-creds: names the owner, hides the value
	script := "#!/usr/bin/env bash\n[ \"$1\" = --user ] && shift; op=$1; name=${2#--name=}\n" +
		"if [ \"$op\" = encrypt ]; then { printf 'ENC:%s:' \"$name\"; base64 -w0; } > \"$4\"\n" +
		"else IFS=: read -r _ n b < \"$3\"; [ \"$n\" = \"$name\" ] || exit 1; printf '%s' \"$b\" | base64 -d; fi\n"
	if err := os.WriteFile(creds, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOTS_CREDS", creds)
	t.Setenv("DOTS_GH_TOKENS_DIR", filepath.Join(dir, "enc"))
	t.Setenv("DOTS_GH_TOKENS", filepath.Join(dir, "none"))
	t.Setenv("DOTS_GH_MODE", "service")
	orig := verifyGitHubToken
	defer func() { verifyGitHubToken = orig }()
	verifyGitHubToken = func(string) (string, error) { return "octo", nil }

	put := ask(r.h, "PUT", "/api/gh-tokens", "owner", "", `{"owner":"Acme","token":"ghp_secretvalue"}`)
	if put.Code != 200 || strings.Contains(put.Body.String(), "ghp_secretvalue") || !strings.Contains(put.Body.String(), "octo") {
		t.Fatalf("put = %d %s", put.Code, put.Body)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "enc", "acme.cred"))
	if err != nil || strings.Contains(string(raw), "ghp_secretvalue") {
		t.Fatalf("the file must exist and hold no clear token: %v", err)
	}
	list := ask(r.h, "GET", "/api/gh-tokens", "owner", "", "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), `"owner":"acme"`) || strings.Contains(list.Body.String(), "ghp_") {
		t.Fatalf("list = %d %s", list.Code, list.Body)
	}
	if !strings.Contains(list.Body.String(), `"mode":"service"`) {
		t.Fatalf("the list must say the identity mode: %s", list.Body)
	}
	origProbe := ghCLIProbe
	defer func() { ghCLIProbe = origProbe }()
	ghCLIProbe = func() (string, string) { return "ok", "octo" }
	t.Setenv("DOTS_GH_MODE", "human")
	if hm := ask(r.h, "GET", "/api/gh-tokens", "owner", "", ""); !strings.Contains(hm.Body.String(), `"mode":"human"`) {
		t.Fatalf("human mode not reported: %s", hm.Body)
	}
	if !strings.Contains(hm0(r), `"state":"ok"`) {
		t.Fatalf("human mode must say whether gh is signed in")
	}
	t.Setenv("DOTS_GH_MODE", "")
	if v := ask(r.h, "PUT", "/api/gh-tokens", "visitor", "", `{"owner":"x","token":"y"}`); v.Code == 200 {
		t.Fatalf("a visitor wrote a token: %d", v.Code)
	}
	if v := ask(r.h, "GET", "/api/gh-tokens", "visitor", "", ""); v.Code == 200 {
		t.Fatalf("a visitor listed the tokens: %d", v.Code)
	}
	for _, body := range []string{`{"owner":"a/b","token":"x"}`, `{"owner":"acme","token":""}`, `{"owner":"acme","token":"two words"}`} {
		if bad := ask(r.h, "PUT", "/api/gh-tokens", "owner", "", body); bad.Code != 400 {
			t.Errorf("%s = %d, want 400", body, bad.Code)
		}
	}
	verifyGitHubToken = func(string) (string, error) { return "", errGitHubRefused }
	if no := ask(r.h, "PUT", "/api/gh-tokens", "owner", "", `{"owner":"beta","token":"nope"}`); no.Code != 422 {
		t.Errorf("a token GitHub refuses = %d, want 422", no.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "enc", "beta.cred")); err == nil {
		t.Error("a refused token was stored")
	}
	if del := ask(r.h, "DELETE", "/api/gh-tokens?owner=acme", "owner", "", ""); del.Code != 200 {
		t.Fatalf("delete = %d", del.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "enc", "acme.cred")); err == nil {
		t.Error("the token is still there after delete")
	}
}

func hm0(r *rig) string { return ask(r.h, "GET", "/api/gh-tokens", "owner", "", "").Body.String() }
