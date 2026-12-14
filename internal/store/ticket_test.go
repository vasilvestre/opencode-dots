package store

import (
	"context"
	"encoding/json"
	"testing"
)

// BAP tickets land in the store through bin/jira-poll, and the launcher lists them by project.
func TestTicketsAreListedByProjectAndLimit(t *testing.T) {
	ctx := context.Background()
	s, p, a := sourcedFixture(t)
	for _, ref := range []string{"jira:BAP-11", "jira:BAP-13", "jira:SMSP-140"} {
		_, _, err := s.RecordSourced(ctx, Sourced{ProjectID: p.ID, Ref: ref, Title: "T " + ref, Payload: json.RawMessage(`{}`), SourceEvent: ref, Kind: "jira", ActorID: a.ID})
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Tickets(ctx, "BAP", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("BAP tickets = %d, want 2: %+v", len(got), got)
	}
	for _, tk := range got {
		if tk.Ref != "jira:BAP-11" && tk.Ref != "jira:BAP-13" {
			t.Fatalf("unexpected ticket %q", tk.Ref)
		}
		if tk.Title != "T "+tk.Ref || tk.State == "" {
			t.Fatalf("ticket = %+v", tk)
		}
	}
	one, err := s.Tickets(ctx, "BAP", 1)
	if err != nil || len(one) != 1 {
		t.Fatalf("limit: %v %+v", err, one)
	}
	none, err := s.Tickets(ctx, "DS", 50)
	if err != nil || len(none) != 0 {
		t.Fatalf("empty project: %v %+v", err, none)
	}
}
