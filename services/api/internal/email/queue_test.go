package email

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

type flaky struct{ down bool }

func (f *flaky) Send(context.Context, Message) error {
	if f.down {
		return errors.New("down")
	}
	return nil
}

func TestQueueKeepsRetriesAndForgets(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`delete from email_outbox`); err != nil {
		t.Fatal(err)
	}
	f := &flaky{down: true}
	q := &Queue{Inner: f, DB: db, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	count := func(want int) {
		t.Helper()
		var n int
		if err := db.QueryRow(`select count(*) from email_outbox`).Scan(&n); err != nil || n != want {
			t.Fatalf("queued: got %d (%v), want %d", n, err, want)
		}
	}
	ctx := context.Background()
	_ = q.Send(ctx, Message{To: "a@b.test", Text: "https://x/portal/accept?token=secret"})
	count(0)
	if q.Send(ctx, Message{To: "a@b.test", Text: "hello"}) == nil {
		t.Fatal("the first failure must still be reported")
	}
	count(1)
	due := func() {
		t.Helper()
		if _, err := db.Exec(`update email_outbox set next_at = now()`); err != nil {
			t.Fatal(err)
		}
		if err := q.Retry(ctx); err != nil {
			t.Fatal(err)
		}
	}
	due()
	count(1)
	f.down = false
	due()
	count(0)
}
