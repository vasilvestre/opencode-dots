package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestModelCalls(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "dots.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	s.clock = func() time.Time { return now.Add(-100 * 24 * time.Hour) }
	if err := s.RecordModelCall(ctx, ModelCall{Repo: "o/a", Model: "m1", Provider: "p", Bytes: 10, SHA256: "aa"}); err != nil {
		t.Fatal(err)
	}
	s.clock = func() time.Time { return now }
	for _, r := range []string{"o/a", "o/b"} {
		if err := s.RecordModelCall(ctx, ModelCall{Repo: r, Model: "m2"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordModelCall(ctx, ModelCall{}); err == nil {
		t.Error("a row without a repository was accepted")
	}
	got, _ := s.ModelCalls(ctx, "o/a", time.Time{})
	if len(got) != 2 || got[0].Model != "m2" || got[1].Bytes != 10 {
		t.Errorf("o/a newest first = %+v", got)
	}
	if got, _ = s.ModelCalls(ctx, "o/a", now.Add(-time.Hour)); len(got) != 1 {
		t.Errorf("since filter = %+v", got)
	}
	if n, _ := s.PruneModelCalls(ctx, now.Add(-90*24*time.Hour)); n != 1 {
		t.Errorf("pruned %d, want 1", n)
	}
	if got, _ = s.ModelCalls(ctx, "o/a", time.Time{}); len(got) != 1 {
		t.Errorf("after prune = %+v", got)
	}
}
