package main

import (
	"net/http"
	"strings"

	"opencode-dots/internal/opencodelog"
)

// Caps on the transcript payload: a stalled session can hold thousands of
// messages, and the page reads them to see where the agent stopped.
const (
	transcriptMaxMessages = 400
	transcriptMaxText     = 2000
)

// transcriptResponse is what GET /api/transcript answers.
type transcriptResponse struct {
	Session   string                `json:"session"`
	Messages  []opencodelog.Message `json:"messages"`
	Truncated bool                  `json:"truncated"`
}

// sessionID keeps an opencode session id from reaching a query as a path or a
// value: ses_ then alnum, the shape opencode writes. Same discipline as logID.
func sessionID(id string) bool {
	if !strings.HasPrefix(id, "ses_") || len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, c := range id[4:] {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// transcript answers /api/transcript?session=: the messages and tool calls of
// one opencode session. A missing database or an unreadable one answers an empty
// list, never a 500; a bad id is a 400.
func (d *dash) transcript(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("session")
	if !sessionID(id) {
		writeJSONStatus(w, 400, map[string]string{"error": "bad session"})
		return
	}
	res := transcriptResponse{Session: id, Messages: []opencodelog.Message{}}
	if d.opencodeDB != "" {
		if msgs, err := opencodelog.Transcript(d.opencodeDB, id); err == nil {
			res.Messages, res.Truncated = capTranscript(msgs)
			if res.Messages == nil {
				res.Messages = []opencodelog.Message{}
			}
		}
	}
	writeJSON(w, res)
}

// capTranscript keeps the payload small: at most transcriptMaxMessages
// messages, each text at most transcriptMaxText runes. Truncated says whether
// anything was cut.
func capTranscript(msgs []opencodelog.Message) ([]opencodelog.Message, bool) {
	truncated := false
	if len(msgs) > transcriptMaxMessages {
		msgs = msgs[:transcriptMaxMessages]
		truncated = true
	}
	for i := range msgs {
		if runes := []rune(msgs[i].Text); len(runes) > transcriptMaxText {
			msgs[i].Text = string(runes[:transcriptMaxText])
			truncated = true
		}
	}
	return msgs, truncated
}
