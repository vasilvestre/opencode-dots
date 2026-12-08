// Package opencodelog reads opencode's session database, read-only, to show
// where the time of an agent session went. A run's log names no session, so
// sessions are matched by directory and by the run's time window.
package opencodelog

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Gap is a stretch of a session where nothing was recorded as running.
type Gap struct {
	Start  string  `json:"start"`
	Secs   float64 `json:"secs"`
	Before string  `json:"before"` // what ended just before the silence
}

// Tool is the total time and count of one tool in a session.
type Tool struct {
	Name   string  `json:"name"`
	Calls  int     `json:"calls"`
	Secs   float64 `json:"secs"`
	Failed int     `json:"failed,omitempty"`
}

// Session is one opencode session.
type Session struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Dir       string  `json:"dir"`
	Agent     string  `json:"agent,omitempty"`
	Model     string  `json:"model,omitempty"`
	Start     string  `json:"start"`
	End       string  `json:"end"`
	Secs      float64 `json:"secs"`
	Cost      float64 `json:"cost_usd,omitempty"`
	TokensIn  int64   `json:"tokens_in"`
	TokensOut int64   `json:"tokens_out"`
	CacheRead int64   `json:"tokens_cache_read"`
	Messages  int     `json:"messages"`
	Tools     []Tool  `json:"tools,omitempty"`
	Gaps      []Gap   `json:"slowest_gaps,omitempty"`
}

// queries differ between opencode's schemas: v1 keeps sessions in session, message and part;
// v2 (opencode 2.x) in session_v2, session_message and session_part, and leaves v1 frozen.
type queries struct {
	sessions, tools, replies, messages, parts string
}

var (
	v1 = queries{
		sessions: `select id, title, directory, coalesce(agent,''), coalesce(model,''),
		time_created, time_updated, cost, tokens_input, tokens_output, tokens_cache_read,
		(select count(*) from message m where m.session_id = s.id)
		from session s`,
		tools: `select json_extract(data,'$.tool'), json_extract(data,'$.state.status'),
		json_extract(data,'$.state.time.start'), json_extract(data,'$.state.time.end')
		from part where session_id = ? and json_extract(data,'$.type') = 'tool'`,
		replies: `select json_extract(data,'$.time.created'), json_extract(data,'$.time.completed')
		from message where session_id = ? and json_extract(data,'$.role') = 'assistant'`,
		messages: `select id, coalesce(json_extract(data,'$.role'),''),
		coalesce(json_extract(data,'$.time.created'),0), coalesce(json_extract(data,'$.text'),'')
		from message where session_id = ? order by time_created, id`,
		parts: `select message_id, coalesce(json_extract(data,'$.type'),''),
		coalesce(json_extract(data,'$.text'),''), coalesce(json_extract(data,'$.tool'),''),
		coalesce(json_extract(data,'$.state.title'),''), coalesce(json_extract(data,'$.state.status'),'')
		from part where session_id = ? and json_extract(data,'$.type') in ('text','tool')
		order by message_id, id`,
	}
	v2 = queries{
		sessions: `select id, coalesce(title,''), directory, coalesce(agent,''), coalesce(model,''),
		time_created, time_updated, cost, tokens_input, tokens_output, tokens_cache_read,
		(select count(*) from session_message m where m.session_id = s.id)
		from session_v2 s`,
		tools: `select json_extract(data,'$.name'), json_extract(data,'$.state.status'),
		coalesce(json_extract(data,'$.time.ran'), json_extract(data,'$.time.created')), json_extract(data,'$.time.completed')
		from session_part where session_id = ? and type = 'tool'`,
		replies: `select json_extract(data,'$.time.created'), json_extract(data,'$.time.completed')
		from session_message where session_id = ? and type = 'assistant'`,
		messages: `select id, type, time_created, coalesce(json_extract(data,'$.text'),'')
		from session_message where session_id = ? order by seq`,
		parts: `select message_id, type, coalesce(json_extract(data,'$.text'),''),
		coalesce(json_extract(data,'$.name'),''), coalesce(json_extract(data,'$.state.title'),''),
		coalesce(json_extract(data,'$.state.status'),'')
		from session_part where session_id = ? and type in ('text','tool')
		order by message_id, ordinal`,
	}
)

// pick returns the queries of the schema this database has: v2 when it exists.
func pick(d *sql.DB) (queries, error) {
	var n int
	err := d.QueryRow(`select count(*) from sqlite_master where type = 'table' and name = 'session_v2'`).Scan(&n)
	if n > 0 {
		return v2, err
	}
	return v1, err
}

// DefaultDB is where opencode keeps its sessions.
func DefaultDB() string {
	if p := os.Getenv("OPENCODE_DB"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "opencode", "opencode.db")
}

// scan runs a query and calls each for every row, closing and checking the rows.
func scan(d *sql.DB, each func(*sql.Rows) error, q string, args ...any) error {
	rows, err := d.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// minGap is the shortest silence worth reporting, in milliseconds.
const minGap = 1000

// modelName turns v2's {"id":..,"providerID":..} into provider/id; a plain name stays as it is.
func modelName(m string) string {
	var v struct{ ID, ProviderID string }
	if json.Unmarshal([]byte(m), &v) != nil || v.ID == "" {
		return m
	}
	if v.ProviderID == "" {
		return v.ID
	}
	return v.ProviderID + "/" + v.ID
}

func iso(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }

// ForRun returns the sessions opened under dir that started within [from, to],
// padded by a minute each side.
func ForRun(db, dir string, from, to time.Time) ([]Session, error) {
	if _, err := os.Stat(db); err != nil {
		return nil, fmt.Errorf("opencode database: %w", err)
	}
	d, err := sql.Open("sqlite", "file:"+url.PathEscape(db)+"?mode=ro&_pragma=busy_timeout(3000)")
	if err != nil {
		return nil, err
	}
	defer d.Close()
	q, err := pick(d)
	if err != nil {
		return nil, err
	}
	pad := time.Minute
	var out []Session
	err = scan(d, func(rows *sql.Rows) error {
		var s Session
		var c, u int64
		if err := rows.Scan(&s.ID, &s.Title, &s.Dir, &s.Agent, &s.Model, &c, &u,
			&s.Cost, &s.TokensIn, &s.TokensOut, &s.CacheRead, &s.Messages); err != nil {
			return err
		}
		s.Start, s.End, s.Secs = iso(c), iso(u), float64(u-c)/1000
		s.Model = modelName(s.Model)
		out = append(out, s)
		return nil
	}, q.sessions+`
		where (directory = ?1 or directory like ?1 || '/%') and time_created between ?2 and ?3
		order by time_created`,
		dir, from.Add(-pad).UnixMilli(), to.Add(pad).UnixMilli())
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err := fill(d, q, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type span struct {
	start, end int64
	label      string
}

// fill adds the tool totals and the longest silences. A silence is time with no
// tool running and no message in flight, which is the model thinking or waiting
// on the provider.
func fill(d *sql.DB, q queries, s *Session) error {
	var spans []span
	tools := map[string]*Tool{}

	err := scan(d, func(rows *sql.Rows) error {
		var name, status sql.NullString
		var st, en sql.NullInt64
		if err := rows.Scan(&name, &status, &st, &en); err != nil {
			return err
		}
		if !st.Valid || !en.Valid {
			return nil
		}
		t := tools[name.String]
		if t == nil {
			t = &Tool{Name: name.String}
			tools[name.String] = t
		}
		t.Calls++
		t.Secs += float64(en.Int64-st.Int64) / 1000
		if status.String == "error" {
			t.Failed++
		}
		spans = append(spans, span{st.Int64, en.Int64, "tool " + name.String})
		return nil
	}, q.tools, s.ID)
	if err != nil {
		return err
	}
	err = scan(d, func(rows *sql.Rows) error {
		var st, en sql.NullInt64
		if err := rows.Scan(&st, &en); err != nil {
			return err
		}
		if st.Valid && en.Valid {
			spans = append(spans, span{st.Int64, en.Int64, "model reply"})
		}
		return nil
	}, q.replies, s.ID)
	if err != nil {
		return err
	}

	for _, t := range tools {
		s.Tools = append(s.Tools, *t)
	}
	sort.Slice(s.Tools, func(i, j int) bool { return s.Tools[i].Secs > s.Tools[j].Secs })
	s.Gaps = gaps(spans, 5)
	return nil
}

// gaps returns the n longest uncovered stretches between spans.
func gaps(spans []span, n int) []Gap {
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var out []Gap
	var reach int64
	var label string
	for _, sp := range spans {
		if reach > 0 && sp.start-reach >= minGap {
			out = append(out, Gap{Start: iso(reach), Secs: float64(sp.start-reach) / 1000, Before: label})
		}
		if sp.end > reach {
			reach, label = sp.end, sp.label
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Secs > out[j].Secs })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// Print writes the session as text: totals, the slowest tools, the longest silences.
// clock formats a timestamp for display.
func (s Session) Print(w io.Writer, clock func(string) string) {
	fmt.Fprintf(w, "%s  %s  %s  %.0fs  $%.2f\n  %s  %d messages  tokens in %d out %d cache %d\n",
		s.ID, strings.TrimSpace(s.Agent), s.Model, s.Secs, s.Cost,
		clock(s.Start), s.Messages, s.TokensIn, s.TokensOut, s.CacheRead)
	for _, t := range s.Tools[:min(len(s.Tools), 5)] {
		fmt.Fprintf(w, "  tool %-12s %3d calls %7.1fs  %d failed\n", t.Name, t.Calls, t.Secs, t.Failed)
	}
	for _, g := range s.Gaps {
		fmt.Fprintf(w, "  silence %6.1fs at %s after %s\n", g.Secs, clock(g.Start), g.Before)
	}
}
