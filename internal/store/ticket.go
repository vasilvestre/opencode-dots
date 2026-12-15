package store

import "context"

// Ticket is a tracker ticket recorded as a work item: the key, the title and the state, which is
// what a launcher shows. The payload stays in the store.
type Ticket struct {
	Ref   string `json:"ref"`
	Title string `json:"title"`
	State string `json:"state"`
}

// Tickets lists the tickets of a tracker project (ABC for jira:ABC-11), the most recently updated
// first. A project nothing recorded yet returns an empty list, not an error.
func (s *Store) Tickets(ctx context.Context, project string, limit int) ([]Ticket, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.ref, w.title, w.state FROM work_item w JOIN work_item_ref r ON r.work_item_id = w.id
		WHERE r.ref LIKE ? ORDER BY w.updated_at DESC LIMIT ?`, "jira:"+project+"-%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ticket{}
	for rows.Next() {
		var t Ticket
		if err := rows.Scan(&t.Ref, &t.Title, &t.State); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
