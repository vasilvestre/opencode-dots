package opencodelog

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestGaps(t *testing.T) {
	g := gaps([]span{{0, 1000, "a"}, {1000, 2000, "b"}, {12000, 13000, "c"}, {13500, 14000, "d"}}, 5)
	if len(g) != 2 || g[0].Secs != 10 || g[0].Before != "b" {
		t.Fatalf("gaps = %+v", g)
	}
}

func TestForRun(t *testing.T) {
	db := filepath.Join(t.TempDir(), "o.db")
	d, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ms := now.UnixMilli()
	for _, q := range []string{
		"create table session (id, title, directory, agent, model, time_created, time_updated, cost, tokens_input, tokens_output, tokens_cache_read)",
		"create table message (id, session_id, data)",
		"create table part (id, session_id, data)",
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	d.Exec("insert into session values ('s1','t','/st/x','build','m',?,?,0.5,1,2,3)", ms, ms+60000)
	d.Exec("insert into session values ('s2','t','/other','build','m',?,?,0,0,0,0)", ms, ms)
	d.Exec(`insert into part values ('p','s1','{"type":"tool","tool":"bash","state":{"status":"completed","time":{"start":1000,"end":4000}}}')`)
	d.Close()
	got, err := ForRun(db, "/st", now, now.Add(time.Minute))
	if err != nil || len(got) != 1 || got[0].ID != "s1" || got[0].Tools[0].Secs != 3 {
		t.Fatalf("got %+v err %v", got, err)
	}
}
