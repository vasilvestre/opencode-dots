package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ModelCall is one agent step: where a repository's text went (ADR 0065). It holds the size
// and the hash of what was sent, never the text.
type ModelCall struct {
	At       time.Time `json:"at"`
	Repo     string    `json:"repo"`
	RunID    string    `json:"run_id"`
	Workflow string    `json:"workflow"`
	Step     string    `json:"step"`
	Model    string    `json:"model"`
	Provider string    `json:"provider"`
	Bytes    int64     `json:"bytes"`
	SHA256   string    `json:"sha256"`
}

// RecordModelCall appends one row stamped with the server's clock.
func (s *Store) RecordModelCall(ctx context.Context, c ModelCall) error {
	if strings.TrimSpace(c.Repo) == "" {
		return errors.New("store: a model call names a repository")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO model_call (at, repo, run_id, workflow, step, model, provider, bytes, sha256)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stamp(s.clock()), clip(c.Repo), clip(c.RunID), clip(c.Workflow), clip(c.Step), clip(c.Model), clip(c.Provider), c.Bytes, clip(c.SHA256))
	return err
}

// ModelCalls lists the rows of one repository, newest first, from since on (zero: all).
func (s *Store) ModelCalls(ctx context.Context, repo string, since time.Time) ([]ModelCall, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT at, repo, run_id, workflow, step, model, provider, bytes, sha256
		FROM model_call WHERE repo = ? AND at >= ? ORDER BY at DESC, id DESC`, repo, stamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelCall{}
	for rows.Next() {
		var c ModelCall
		var at string
		if err := rows.Scan(&at, &c.Repo, &c.RunID, &c.Workflow, &c.Step, &c.Model, &c.Provider, &c.Bytes, &c.SHA256); err != nil {
			return nil, err
		}
		c.At = parseTime(at)
		out = append(out, c)
	}
	return out, rows.Err()
}

// PruneModelCalls deletes the rows older than before and returns how many it deleted.
func (s *Store) PruneModelCalls(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM model_call WHERE at < ?`, stamp(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
