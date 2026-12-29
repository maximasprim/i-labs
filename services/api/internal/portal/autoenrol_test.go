package portal

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

func TestPaidSinglePlaceEnrolsOnce(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	one := func(q string, args ...any) (v string) {
		t.Helper()
		if err := db.QueryRow(q, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	tag := one(`select substr(gen_random_uuid()::text, 1, 8)`)
	user := one(`insert into auth.users (id, email, email_confirmed_at) values (gen_random_uuid(), $1, now()) returning id`, tag+"@example.test")
	course := one(`insert into courses (slug, title, summary, format, status) values ($1, 'T', 'S', 'online', 'published') returning id`, "auto-"+tag)
	reg := one(`insert into course_registrations (reference, course_id, full_name, email, seats, consent_at) values ($1, $2, 'A', $3, 1, now()) returning id`, "TR-"+tag, course, tag+"@example.test")
	s := Service{DB: db, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	enrolled := func(want string) {
		t.Helper()
		req := httptest.NewRequest("GET", "/learning", nil)
		s.learning(httptest.NewRecorder(), req.WithContext(context.WithValue(req.Context(), clientKey{}, Client{ID: user})))
		if got := one(`select count(*) from course_enrolments where user_id = $1`, user); got != want {
			t.Fatalf("enrolments: got %s, want %s", got, want)
		}
	}
	enrolled("0") // not paid
	one(`insert into payments (registration_id, provider, amount_kes, status) values ($1, 'mpesa', 1, 'paid') returning id`, reg)
	enrolled("1")
	one(`delete from course_enrolments where user_id = $1 returning id`, user)
	enrolled("0") // unenrolling stays final
}
