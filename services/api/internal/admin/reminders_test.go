package admin

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/primus-solutions/api/internal/email"
)

type countSender struct{ subjects map[string]int }

func (c countSender) Send(_ context.Context, m email.Message) error {
	c.subjects[m.Subject]++
	return nil
}

func TestFollowUpReminderSentOncePerDate(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var id, ref string
	err = db.QueryRow(`insert into project_inquiries (reference, full_name, email, description, follow_up_at, consent_at)
		values ('PM-REMIND-' || substr(gen_random_uuid()::text,1,8), 'R', 'r@example.test', 'A reminder test lead.', now() - interval '1 hour', now())
		returning id, reference`).Scan(&id, &ref)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`delete from project_inquiries where id = $1`, id) //nolint:errcheck
	got := countSender{map[string]int{}}
	s := Service{DB: db, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Sender: got, NotifyFallback: "team@example.test"}
	send := func(want int) {
		if err := s.SendFollowUpReminders(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := got.subjects["Follow-up due: "+ref]; n != want {
			t.Fatalf("reminders for %s: got %d, want %d", ref, n, want)
		}
	}
	send(1)
	send(1)
	if _, err := db.Exec(`update project_inquiries set follow_up_at = now() - interval '1 minute' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	send(2)
}
