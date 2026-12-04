package backend

// Emailio addition: what hasn't reached the calendar server yet, and giving
// stuck changes another chance once the server can be reached again.
//
// Upstream gives each queued change 3 tries and then leaves it in the queue
// for good. When Google sign-in expires, every sync burns one try, so new
// events silently stay in Emailio only, even after the user signs in again.

import (
	"encoding/json"
	"fmt"
)

// PendingWrite describes one change still waiting to be sent to the server.
type PendingWrite struct {
	SourceID    string `json:"sourceId"`
	CalendarID  string `json:"calendarId"`
	EventID     string `json:"eventId,omitempty"`
	Op          string `json:"op"`
	Summary     string `json:"summary"`
	DTStartUnix int64  `json:"dtstartUnix"`
	Attempt     int    `json:"attempt"`
	LastError   string `json:"lastError,omitempty"`
}

// ListPending returns every queued change, oldest first, including ones that
// have used up their tries.
func (q *PendingQueue) ListPending() ([]PendingWrite, error) {
	rows, err := q.store.DB().Query(`
		SELECT source_id, calendar_id, COALESCE(event_id, ''), op,
		       payload_json, attempt, COALESCE(last_error, '')
		FROM pending_writes
		ORDER BY created_unix ASC`)
	if err != nil {
		return nil, fmt.Errorf("list pending_writes: %w", err)
	}
	defer rows.Close()

	out := []PendingWrite{}
	for rows.Next() {
		var w PendingWrite
		var payloadJSON string
		if err := rows.Scan(&w.SourceID, &w.CalendarID, &w.EventID, &w.Op,
			&payloadJSON, &w.Attempt, &w.LastError); err != nil {
			return nil, fmt.Errorf("scan pending_writes: %w", err)
		}
		var p pendingPayload
		if json.Unmarshal([]byte(payloadJSON), &p) == nil {
			w.Summary = p.Summary
			w.DTStartUnix = p.DTStartUnix
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// RetryTransportFailures resets the tries of the source's queued changes that
// gave up because the server couldn't be reached or sign-in failed (both are
// reported as ErrTransport). Changes the server itself refused are left
// alone. Returns how many were reset.
func (q *PendingQueue) RetryTransportFailures(sourceID string) (int64, error) {
	res, err := q.store.DB().Exec(`
		UPDATE pending_writes
		SET attempt = 0
		WHERE source_id = ? AND attempt >= ? AND last_error LIKE ?`,
		sourceID, pendingMaxAttempts, "%"+ErrTransport.Error()+"%")
	if err != nil {
		return 0, fmt.Errorf("reset pending_writes: %w", err)
	}
	return res.RowsAffected()
}

// Calendar_ListPendingWrites returns the changes not yet sent to their
// calendar server. Empty when the extension is disabled.
func (b *CalendarBridge) Calendar_ListPendingWrites() ([]PendingWrite, error) {
	if !b.gateEnabled() {
		return []PendingWrite{}, nil
	}
	if err := b.ensureInit(); err != nil {
		return nil, err
	}
	if b.api == nil || b.api.queue == nil {
		return []PendingWrite{}, nil
	}
	return b.api.queue.ListPending()
}
