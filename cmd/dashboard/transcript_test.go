package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// transcriptDB builds a temporary opencode database with the v2 schema, which
// is the shape opencodelog reads first, and returns its path with the handle.
func transcriptDB(t *testing.T) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "o.db")
	d, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"create table session_v2 (id)",
		"create table session_message (id, session_id, type, seq, time_created, time_updated, data)",
		"create table session_part (message_id, session_id, ordinal, type, call_id, time_created, time_updated, data)",
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return path, d
}

func getTranscript(t *testing.T, db, session string) (int, transcriptResponse, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/transcript?session="+url.QueryEscape(session), nil)
	(&dash{opencodeDB: db}).transcript(rec, req)
	var res transcriptResponse
	body := rec.Body.String()
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &res); err != nil {
			t.Fatalf("unmarshal %q: %v", body, err)
		}
	}
	return rec.Code, res, body
}

func TestTranscriptSession(t *testing.T) {
	db, d := transcriptDB(t)
	for _, q := range []string{
		`insert into session_message values ('m1','ses_abc12345','user',0,1000,1000,'{"text":"hello","time":{"created":1000}}')`,
		`insert into session_message values ('m2','ses_abc12345','assistant',1,2000,2000,'{"time":{"created":2000}}')`,
		`insert into session_part values ('m2','ses_abc12345',0,'text',null,2000,2000,'{"type":"text","text":"hi there"}')`,
		`insert into session_part values ('m2','ses_abc12345',1,'tool',null,2000,2000,'{"type":"tool","name":"read","state":{"status":"completed","title":"Read x"}}')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()

	code, res, body := getTranscript(t, db, "ses_abc12345")
	if code != http.StatusOK {
		t.Fatalf("code %d: %s", code, body)
	}
	if res.Session != "ses_abc12345" || len(res.Messages) != 2 || res.Truncated {
		t.Fatalf("res = %+v", res)
	}
	u, a := res.Messages[0], res.Messages[1]
	if u.Role != "user" || u.Time != 1000 || u.Text != "hello" || len(u.Tools) != 0 {
		t.Errorf("user = %+v", u)
	}
	if a.Role != "assistant" || a.Time != 2000 || a.Text != "hi there" || len(a.Tools) != 1 {
		t.Errorf("assistant = %+v", a)
	}
	if tl := a.Tools[0]; tl.Name != "read" || tl.Title != "Read x" || tl.Status != "completed" {
		t.Errorf("tool = %+v", tl)
	}
}

func TestTranscriptUnknown(t *testing.T) {
	db, d := transcriptDB(t)
	d.Close()

	code, res, body := getTranscript(t, db, "ses_doesnotexist")
	if code != http.StatusOK {
		t.Fatalf("an unknown session is an empty list, not %d: %s", code, body)
	}
	if len(res.Messages) != 0 || res.Truncated {
		t.Errorf("res = %+v", res)
	}
	if !strings.Contains(body, `"messages":[]`) {
		t.Errorf("an empty list must encode as [], got %s", body)
	}
}

func TestTranscriptBadID(t *testing.T) {
	db, d := transcriptDB(t)
	d.Close()

	if code, _, _ := getTranscript(t, db, "not a session"); code != http.StatusBadRequest {
		t.Errorf("a bad id should be 400, got %d", code)
	}
}

func TestTranscriptTruncated(t *testing.T) {
	db, d := transcriptDB(t)
	for i := 0; i < transcriptMaxMessages+1; i++ {
		data := fmt.Sprintf(`{"time":{"created":%d}}`, 1000+i)
		if i == 0 {
			data = fmt.Sprintf(`{"text":%q,"time":{"created":%d}}`, strings.Repeat("x", transcriptMaxText+500), 1000+i)
		}
		if _, err := d.Exec("insert into session_message values (?,?,?,?,?,?,?)",
			fmt.Sprintf("m%d", i), "ses_trunc12345", "assistant", i, 1000+i, 1000+i, data); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()

	code, res, body := getTranscript(t, db, "ses_trunc12345")
	if code != http.StatusOK {
		t.Fatalf("code %d: %s", code, body)
	}
	if !res.Truncated {
		t.Error("truncated should be true")
	}
	if len(res.Messages) != transcriptMaxMessages {
		t.Errorf("want %d messages, got %d", transcriptMaxMessages, len(res.Messages))
	}
	if n := len([]rune(res.Messages[0].Text)); n != transcriptMaxText {
		t.Errorf("first text cut to %d runes, want %d", n, transcriptMaxText)
	}
}
