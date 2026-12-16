package repos

import (
	"strings"
	"testing"
)

func showcaseDoc(block string) string {
	return "version: 1\nrepos:\n  acme/app:\n    " + block + "\n"
}

func TestShowcaseEmitsRuleOnPush(t *testing.T) {
	doc, err := Parse([]byte(showcaseDoc("showcase: true")))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 {
		t.Fatalf("rules = %+v", out.Rules)
	}
	rule := out.Rules[0]
	if rule.Workflow != "showcase-repo" || len(rule.On) != 1 || rule.On[0] != "push" || rule.Scope != "" {
		t.Fatalf("rule = %+v", rule)
	}
}

func TestShowcaseScope(t *testing.T) {
	doc, err := Parse([]byte(showcaseDoc("showcase: {scope: vasilvestre}")))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || out.Rules[0].Scope != "vasilvestre" {
		t.Fatalf("rules = %+v", out.Rules)
	}
}

func TestShowcaseInvalidValues(t *testing.T) {
	for _, c := range []struct{ name, block, want string }{
		{"wrong type", `showcase: "yes"`, "must be true or a block"},
		{"empty scope", "showcase: {scope: \"\"}", "scope must be a non-empty string"},
		{"bad agent", "showcase: {agent: \"yes\"}", "agent must be true or false"},
		{"bogus option", "showcase: {bogus: 1}", "unknown option"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc, err := Parse([]byte(showcaseDoc(c.block)))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = Generate(doc); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %v, want %q", err, c.want)
			}
		})
	}
}

func TestShowcaseFalseDisables(t *testing.T) {
	doc, err := Parse([]byte(showcaseDoc("showcase: false")))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 0 {
		t.Fatalf("rules = %+v", out.Rules)
	}
}

func TestShowcaseAgentInput(t *testing.T) {
	doc, err := Parse([]byte(showcaseDoc("showcase: {agent: true}")))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || out.Rules[0].Inputs["agent"] != "on" {
		t.Fatalf("rules = %+v", out.Rules)
	}
	doc, err = Parse([]byte(showcaseDoc("showcase: {agent: false}")))
	if err != nil {
		t.Fatal(err)
	}
	out, err = Generate(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || out.Rules[0].Inputs["agent"] != "" {
		t.Fatalf("rules = %+v", out.Rules)
	}
}

func TestShowcaseGetsAutonomyInput(t *testing.T) {
	doc, err := Parse([]byte(showcaseDoc("showcase: true\n    autonomy: auto")))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || out.Rules[0].Inputs["autonomy"] != "auto" {
		t.Fatalf("rules = %+v", out.Rules)
	}
}
