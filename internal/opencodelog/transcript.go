package opencodelog

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
)

// Message is one turn of a session: what was said, when, and the tools it ran.
// Time is epoch milliseconds.
type Message struct {
	Role  string     `json:"role"`
	Time  int64      `json:"time"`
	Text  string     `json:"text"`
	Tools []ToolCall `json:"tools,omitempty"`
}

// ToolCall is one tool a message ran: its name, its one-line title and its state.
type ToolCall struct {
	Name   string `json:"name"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
}

// Transcript returns the messages of one session, oldest first, read-only.
// The table names live in the package queries, so a v1 database reads the same
// way as v2. A session with no rows returns an empty slice, not an error.
func Transcript(db, sessionID string) ([]Message, error) {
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
	var out []Message
	index := map[string]int{}
	err = scan(d, func(rows *sql.Rows) error {
		var id, role, text string
		var at int64
		if err := rows.Scan(&id, &role, &at, &text); err != nil {
			return err
		}
		index[id] = len(out)
		out = append(out, Message{Role: role, Time: at, Text: text})
		return nil
	}, q.messages, sessionID)
	if err != nil {
		return nil, err
	}
	err = scan(d, func(rows *sql.Rows) error {
		var msgID, kind, text, name, title, status string
		if err := rows.Scan(&msgID, &kind, &text, &name, &title, &status); err != nil {
			return err
		}
		i, ok := index[msgID]
		if !ok {
			return nil
		}
		if kind == "text" {
			// A v2 user message keeps its text in the message row; v1 and the
			// assistant keep it in a part. Join parts when both exist.
			if out[i].Text != "" {
				out[i].Text += "\n\n"
			}
			out[i].Text += text
			return nil
		}
		out[i].Tools = append(out[i].Tools, ToolCall{Name: name, Title: title, Status: status})
		return nil
	}, q.parts, sessionID)
	if err != nil {
		return nil, err
	}
	return out, nil
}
