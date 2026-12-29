package consult

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/primus-solutions/api/internal/email"
)

type sink struct {
	mu   sync.Mutex
	msgs []email.Message
}

func (s *sink) Send(_ context.Context, m email.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, m)
	return nil
}
func (s *sink) wait(t *testing.T, n int) []email.Message {
	t.Helper()
	for i := 0; i < 100; i++ {
		s.mu.Lock()
		if len(s.msgs) >= n {
			out := append([]email.Message(nil), s.msgs...)
			s.mu.Unlock()
			return out
		}
		s.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected %d emails, got %d", n, len(s.msgs))
	return nil
}

var now = time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC) // a Monday

func setup(t *testing.T) (Service, *sink, *sql.DB) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec(`delete from consultation_requests where full_name like 'ZZ Consult %'`)
		db.Exec(`delete from project_inquiries where full_name like 'ZZ Consult %'`)
		db.Exec(`delete from site_settings where key = 'consultation_availability'`)
	}
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	cfg := DefaultConfig()
	cfg.Enabled, cfg.MinNoticeHours = true, 0
	if err := SaveConfig(context.Background(), db, cfg); err != nil {
		t.Fatal(err)
	}
	sk := &sink{}
	return Service{DB: db, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Sender: sk, NotifyTo: "team@example.com", Now: func() time.Time { return now }}, sk, db
}

func in(name, start string) BookInput {
	return BookInput{FullName: "ZZ Consult " + name, Email: "zz-consult-" + strings.ToLower(name) + "@test.local", Topic: "A customer portal", Timezone: "Europe/London", StartsAt: utc(start)}
}

const slot1 = "2026-10-19T06:00:00Z" // Monday 09:00 in Nairobi

func TestBookCreatesTheConsultationALeadAndEmails(t *testing.T) {
	s, sk, db := setup(t)
	b, err := s.Book(context.Background(), in("Amina", slot1))
	if err != nil || !strings.HasPrefix(b.Reference, "PC-") || b.Minutes != 30 || !b.EndsAt.Equal(utc("2026-10-19T06:30:00Z")) {
		t.Fatalf("book: %+v %v", b, err)
	}
	var status, source, leadStatus string
	var score sql.NullInt64
	var duration int
	err = db.QueryRow(`select c.status, c.duration_minutes, i.source, i.status::text, i.priority_score from consultation_requests c join project_inquiries i on i.id = c.inquiry_id where c.reference=$1`, b.Reference).Scan(&status, &duration, &source, &leadStatus, &score)
	if err != nil || status != "requested" || source != "consultation" || leadStatus != "new" || !score.Valid || score.Int64 < 20 {
		t.Fatalf("rows: %s %s %s %v err=%v", status, source, leadStatus, score, err)
	}
	var consultPoints int
	db.QueryRow(`select (f->>'points')::int from project_inquiries i, jsonb_array_elements(i.score_factors) f where i.reference=$1 and f->>'key'='consultation'`, b.Reference).Scan(&consultPoints)
	if consultPoints != 20 {
		t.Errorf("a consultation booking should earn the consultation points, got %d", consultPoints)
	}
	msgs := sk.wait(t, 2)
	var visitor, team email.Message
	for _, m := range msgs {
		if m.To == "zz-consult-amina@test.local" {
			visitor = m
		} else if m.To == "team@example.com" {
			team = m
		}
	}
	if !strings.Contains(visitor.Text, b.Reference) || !strings.Contains(visitor.Text, "Monday 19 October 2026, 09:00 EAT") || !strings.Contains(visitor.Text, "07:00 BST in your time zone") || !strings.Contains(visitor.Text, "not") && !strings.Contains(visitor.Text, "will confirm") {
		t.Errorf("visitor email: %q", visitor.Text)
	}
	if !strings.Contains(team.Text, "ZZ Consult Amina") || !strings.Contains(team.Subject, b.Reference) {
		t.Errorf("team email: %+v", team)
	}
}

func TestASlotCanOnlyBeTakenOnce(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	if _, err := s.Book(ctx, in("One", slot1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Book(ctx, in("Two", slot1)); !errors.Is(err, ErrUnavailable) {
		t.Errorf("same time twice: %v", err)
	}
	_, slots, _ := s.Slots(ctx, utc("2026-10-19T00:00:00Z"), utc("2026-10-20T00:00:00Z"))
	for _, sl := range slots {
		if sl.Equal(utc(slot1)) {
			t.Error("a booked slot must disappear from the offered list")
		}
	}
	if len(slots) != 15 {
		t.Errorf("the other 15 slots on that day should remain, got %d", len(slots))
	}
	if _, err := s.Book(ctx, in("Three", "2026-10-19T06:30:00Z")); err != nil {
		t.Errorf("the next slot is free: %v", err)
	}
}

func TestTwentyVisitorsRacingForOneSlotProduceExactlyOneBooking(t *testing.T) {
	s, _, db := setup(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	won, lost, other := 0, 0, 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Book(context.Background(), in("Racer"+string(rune('A'+i)), slot1))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				won++
			case errors.Is(err, ErrUnavailable):
				lost++
			default:
				other++
				t.Logf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	var rows int
	db.QueryRow(`select count(*) from consultation_requests where full_name like 'ZZ Consult Racer%'`).Scan(&rows)
	var leads int
	db.QueryRow(`select count(*) from project_inquiries where full_name like 'ZZ Consult Racer%'`).Scan(&leads)
	if won != 1 || lost != 19 || other != 0 || rows != 1 || leads != 1 {
		t.Fatalf("won=%d lost=%d other=%d consultations=%d leads=%d (a lost race must leave no lead behind)", won, lost, other, rows, leads)
	}
}

func TestInvalidTimesAreRefused(t *testing.T) {
	s, _, _ := setup(t)
	for name, start := range map[string]string{
		"not on a slot boundary": "2026-10-19T06:15:00Z", "outside hours": "2026-10-19T15:00:00Z", "weekend": "2026-10-24T06:00:00Z",
		"in the past": "2026-10-05T06:00:00Z", "beyond the horizon": "2026-12-14T06:00:00Z",
	} {
		if _, err := s.Book(context.Background(), in("Bad", start)); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: want ErrUnavailable, got %v", name, err)
		}
	}
}

func TestDisabledBookingAndDailyLimit(t *testing.T) {
	s, _, db := setup(t)
	cfg := LoadConfig(context.Background(), db)
	cfg.MaxPerDay = 2
	SaveConfig(context.Background(), db, cfg)
	s.Book(context.Background(), in("A", slot1))
	s.Book(context.Background(), in("B", "2026-10-19T06:30:00Z"))
	if _, err := s.Book(context.Background(), in("C", "2026-10-19T07:00:00Z")); !errors.Is(err, ErrUnavailable) {
		t.Errorf("a full day must refuse more: %v", err)
	}
	cfg.Enabled = false
	SaveConfig(context.Background(), db, cfg)
	if _, err := s.Book(context.Background(), in("D", "2026-10-20T06:00:00Z")); !errors.Is(err, ErrDisabled) {
		t.Errorf("closed: %v", err)
	}
	if _, slots, _ := s.Slots(context.Background(), utc("2026-10-20T00:00:00Z"), utc("2026-10-21T00:00:00Z")); len(slots) != 0 {
		t.Error("a closed calendar offers nothing")
	}
}

func TestStatusChangesFollowTheRulesAndEmailTheVisitor(t *testing.T) {
	s, sk, db := setup(t)
	ctx := context.Background()
	b, _ := s.Book(ctx, in("Flow", slot1))
	sk.wait(t, 2)
	var id string
	db.QueryRow(`select id from consultation_requests where reference=$1`, b.Reference).Scan(&id)

	if _, from, err := s.Transition(ctx, id, "completed", "", ""); !errors.Is(err, ErrBadStatus) || from != "requested" {
		t.Errorf("requested -> completed must be refused: %v", err)
	}
	row, from, err := s.Transition(ctx, id, "confirmed", "https://meet.example.com/abc", "Prefers mornings")
	if err != nil || from != "requested" || row.Status != "confirmed" || row.MeetingURL != "https://meet.example.com/abc" || row.ConfirmedAt == nil {
		t.Fatalf("confirm: %+v %v", row, err)
	}
	msgs := sk.wait(t, 3)
	last := msgs[len(msgs)-1]
	if last.To != "zz-consult-flow@test.local" || !strings.Contains(last.Subject, "confirmed") || !strings.Contains(last.Text, "https://meet.example.com/abc") || !strings.Contains(last.Text, "09:00 EAT") {
		t.Errorf("confirmation email: %+v", last)
	}
	if _, _, err := s.Transition(ctx, id, "requested", "", ""); !errors.Is(err, ErrBadStatus) {
		t.Errorf("no going back: %v", err)
	}
	if _, _, err := s.Transition(ctx, id, "cancelled", "", "Team unavailable"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	msgs = sk.wait(t, 4)
	if c := msgs[len(msgs)-1]; !strings.Contains(c.Subject, "could not go ahead") || strings.Contains(c.Text, "Team unavailable") {
		t.Errorf("cancellation email must not expose internal notes: %+v", c)
	}
	if _, _, err := s.Transition(ctx, id, "confirmed", "", ""); !errors.Is(err, ErrBadStatus) {
		t.Errorf("a cancelled consultation cannot be confirmed: %v", err)
	}
	if _, _, err := s.Transition(ctx, "00000000-0000-0000-0000-000000000000", "confirmed", "", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	// the cancelled slot is bookable again
	if _, err := s.Book(ctx, in("Again", slot1)); err != nil {
		t.Errorf("a cancelled slot should be free again: %v", err)
	}
}

func TestInvalidSavedSettingsKeepBookingClosed(t *testing.T) {
	_, _, db := setup(t)
	db.Exec(`update site_settings set value = '{"enabled": true, "timezone": "Mars/Base", "slotMinutes": 30}' where key='consultation_availability'`)
	if cfg := LoadConfig(context.Background(), db); cfg.Enabled {
		t.Error("invalid saved settings must never open booking")
	}
}

func TestPublicHandlers(t *testing.T) {
	s, _, db := setup(t)
	h := Handler{Service: s}
	call := func(fn http.HandlerFunc, method, target, body string) (int, map[string]any) {
		rr := httptest.NewRecorder()
		fn(rr, httptest.NewRequest(method, target, bytes.NewBufferString(body)))
		var m map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &m)
		return rr.Code, m
	}
	if code, m := call(h.Config, "GET", "/", ""); code != 200 || m["data"].(map[string]any)["enabled"] != true || m["data"].(map[string]any)["businessTimezone"] != "Africa/Nairobi" {
		t.Errorf("config: %d %v", code, m)
	}
	code, m := call(h.Slots, "GET", "/?from=2026-10-19&to=2026-10-19", "")
	d, _ := m["data"].(map[string]any)
	if code != 200 || len(d["slots"].([]any)) != 16 || d["slots"].([]any)[0] != "2026-10-19T06:00:00Z" {
		t.Errorf("slots: %d %v", code, m)
	}
	for _, q := range []string{"from=19-10-2026", "to=oops", "from=2026-10-01&to=2026-11-30", "from=2026-10-10&to=2026-10-01"} {
		if code, _ := call(h.Slots, "GET", "/?"+q, ""); code != 422 {
			t.Errorf("%s: want 422 got %d", q, code)
		}
	}
	valid := func(over string) string {
		return `{"fullName":"ZZ Consult Handler","email":"zz-consult-h@test.local","topic":"Portal","startsAt":"2026-10-20T06:00:00Z","timezone":"Africa/Nairobi","consent":true` + over + `}`
	}
	if code, m := call(h.Book, "POST", "/", valid("")); code != 201 || !strings.HasPrefix(m["data"].(map[string]any)["reference"].(string), "PC-") {
		t.Fatalf("book: %d %v", code, m)
	}
	if code, m := call(h.Book, "POST", "/", valid("")); code != 409 || m["error"].(map[string]any)["code"] != "slot_unavailable" {
		t.Errorf("taken: %d %v", code, m)
	}
	for name, body := range map[string]string{
		"no consent": strings.Replace(valid(""), `"consent":true`, `"consent":false`, 1), "short name": strings.Replace(valid(""), "ZZ Consult Handler", "A", 1),
		"bad email": strings.Replace(valid(""), "zz-consult-h@test.local", "nope", 1), "bad zone": strings.Replace(valid(""), "Africa/Nairobi", "Mars/Base", 1),
		"bad time": strings.Replace(valid(""), "2026-10-20T06:00:00Z", "tomorrow", 1), "long topic": strings.Replace(valid(""), "Portal", strings.Repeat("x", 501), 1),
	} {
		if code, _ := call(h.Book, "POST", "/", body); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	if code, _ := call(h.Book, "POST", "/", valid(`,"provider":"x"`)); code != 400 {
		t.Errorf("unknown field: %d", code)
	}
	var before, after int
	db.QueryRow(`select count(*) from consultation_requests`).Scan(&before)
	bot := strings.Replace(valid(`,"website":"http://spam"`), "2026-10-20T06:00:00Z", "2026-10-21T06:00:00Z", 1)
	if code, _ := call(h.Book, "POST", "/", bot); code != 201 {
		t.Errorf("honeypot should look successful: %d", code)
	}
	db.QueryRow(`select count(*) from consultation_requests`).Scan(&after)
	if after != before {
		t.Error("a honeypot submission must store nothing")
	}
}
