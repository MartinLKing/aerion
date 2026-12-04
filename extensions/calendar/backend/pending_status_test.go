package backend

import "testing"

func TestPendingQueue_ListPending(t *testing.T) {
	store := newTestStore(t)
	t.Cleanup(func() { _ = store.DB().Close() })
	queue := NewPendingQueue(store, fakeSecrets{password: "x"}, fakeAuth{target: ""}, &recordingEventBus{})
	srcID, calID := seedGoogleSource(t, store, "primary")

	got, err := queue.ListPending()
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("empty queue: got %d rows", len(got))
	}

	if _, err := queue.Enqueue(PendingOp{
		SourceID: srcID, CalendarID: calID, EventID: "ev-1", Op: PendingOpCreate,
		CalendarURL: "primary", UID: "a@aerion-google", Summary: "Dentist", DTStartUnix: 1700000000,
	}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	got, err = queue.ListPending()
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d rows, want 1", len(got))
	}
	w := got[0]
	if w.SourceID != srcID || w.EventID != "ev-1" || w.Op != "create" || w.Summary != "Dentist" || w.DTStartUnix != 1700000000 {
		t.Errorf("unexpected row %+v", w)
	}
}

func TestPendingQueue_RetryTransportFailures(t *testing.T) {
	store := newTestStore(t)
	t.Cleanup(func() { _ = store.DB().Close() })
	queue := NewPendingQueue(store, fakeSecrets{password: "x"}, fakeAuth{target: ""}, &recordingEventBus{})
	srcID, calID := seedGoogleSource(t, store, "primary")

	enqueue := func(uid string) string {
		id, err := queue.Enqueue(PendingOp{SourceID: srcID, CalendarID: calID, Op: PendingOpCreate, CalendarURL: "primary", UID: uid})
		if err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
		return id
	}
	setRow := func(id string, attempt int, lastError string) {
		if _, err := store.DB().Exec(`UPDATE pending_writes SET attempt = ?, last_error = ? WHERE id = ?`, attempt, lastError, id); err != nil {
			t.Fatalf("update: %v", err)
		}
	}
	attemptOf := func(id string) int {
		var n int
		if err := store.DB().QueryRow(`SELECT attempt FROM pending_writes WHERE id = ?`, id).Scan(&n); err != nil {
			t.Fatalf("select: %v", err)
		}
		return n
	}

	signIn := enqueue("signin@aerion-google")
	setRow(signIn, pendingMaxAttempts, "google post event: "+ErrTransport.Error()+": token refresh failed: invalid_grant")
	refused := enqueue("refused@aerion-google")
	setRow(refused, pendingMaxAttempts, "google post event: HTTP 400 Bad Request")
	stillTrying := enqueue("trying@aerion-google")
	setRow(stillTrying, 1, ErrTransport.Error())

	n, err := queue.RetryTransportFailures(srcID)
	if err != nil {
		t.Fatalf("RetryTransportFailures: %v", err)
	}
	if n != 1 {
		t.Errorf("reset %d rows, want 1", n)
	}
	if a := attemptOf(signIn); a != 0 {
		t.Errorf("sign-in failure: attempt = %d, want 0", a)
	}
	if a := attemptOf(refused); a != pendingMaxAttempts {
		t.Errorf("refused by server: attempt = %d, want unchanged", a)
	}
	if a := attemptOf(stillTrying); a != 1 {
		t.Errorf("row with tries left: attempt = %d, want unchanged", a)
	}

	// Another source's rows are not touched.
	if n, _ := queue.RetryTransportFailures("other-source"); n != 0 {
		t.Errorf("other source reset %d rows", n)
	}
}
