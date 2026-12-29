package consult

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/inquiry"
)

const settingsKey = "consultation_availability"

var (
	ErrDisabled    = errors.New("consultation booking is not open")
	ErrUnavailable = errors.New("that time is no longer available")
	ErrBadStatus   = errors.New("that change is not allowed for this consultation")
	ErrNotFound    = errors.New("consultation not found")
)

type Queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

type Service struct {
	DB       *sql.DB
	Log      *slog.Logger
	Sender   email.Sender
	NotifyTo string
	// Recipients, when set, decides who gets the internal notification each time. It replaces NotifyTo.
	Recipients func(context.Context) []string
	Now        func() time.Time // for tests
}

func (s Service) notifyTo() []string {
	if s.Recipients != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.Recipients(ctx)
	}
	if s.NotifyTo != "" {
		return []string{s.NotifyTo}
	}
	return nil
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// LoadConfig returns the saved availability, or the (switched off) defaults if none is saved or it is invalid.
func LoadConfig(ctx context.Context, q Queryer) Config {
	var raw []byte
	if err := q.QueryRowContext(ctx, `select value from site_settings where key = $1`, settingsKey).Scan(&raw); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("loading consultation settings failed", "err", err)
		}
		return DefaultConfig()
	}
	cfg := Config{}
	if json.Unmarshal(raw, &cfg) != nil || cfg.Validate() != nil {
		slog.Error("saved consultation settings are invalid; booking is switched off")
		return DefaultConfig()
	}
	if cfg.Weekly == nil {
		cfg.Weekly = map[string][]Window{}
	}
	if cfg.BlackoutDates == nil {
		cfg.BlackoutDates = []string{}
	}
	return cfg
}

func SaveConfig(ctx context.Context, q Queryer, cfg Config) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `insert into site_settings (key, value, updated_at) values ($1, $2, now())
		on conflict (key) do update set value = excluded.value, updated_at = now()`, settingsKey, b)
	return err
}

func activeBookings(ctx context.Context, q Queryer, from, to time.Time) ([]Booking, error) {
	rows, err := q.QueryContext(ctx, `select preferred_start, duration_minutes from consultation_requests
		where status in ('requested','confirmed') and preferred_start >= $1 and preferred_start < $2`, from.Add(-36*time.Hour), to.Add(36*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Booking
	for rows.Next() {
		var b Booking
		if err := rows.Scan(&b.Start, &b.Minutes); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Slots returns the bookable start times between from and to (at most 14 days).
func (s Service) Slots(ctx context.Context, from, to time.Time) (Config, []time.Time, error) {
	cfg := LoadConfig(ctx, s.DB)
	if !cfg.Enabled {
		return cfg, []time.Time{}, nil
	}
	booked, err := activeBookings(ctx, s.DB, from, to)
	if err != nil {
		return cfg, nil, err
	}
	slots, err := Slots(cfg, from, to, s.now(), booked)
	return cfg, slots, err
}

type BookInput struct {
	FullName string
	Email    string
	Topic    string
	Timezone string // the visitor's, used only to word the emails
	StartsAt time.Time
}

type Booked struct {
	Reference string    `json:"reference"`
	StartsAt  time.Time `json:"startsAt"`
	EndsAt    time.Time `json:"endsAt"`
	Minutes   int       `json:"durationMinutes"`
}

func newReference() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("PC-%s-%X", time.Now().UTC().Format("060102"), b)
}

// Book reserves a slot and creates a lead for the team. Bookings are serialised with a database lock and a
// unique index, so two visitors can never hold the same time.
func (s Service) Book(ctx context.Context, in BookInput) (Booked, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Booked{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock(7342001)`); err != nil {
		return Booked{}, err
	}
	cfg := LoadConfig(ctx, tx)
	if !cfg.Enabled {
		return Booked{}, ErrDisabled
	}
	start := in.StartsAt.UTC()
	booked, err := activeBookings(ctx, tx, start, start)
	if err != nil {
		return Booked{}, err
	}
	if !IsAvailable(cfg, start, s.now(), booked) {
		return Booked{}, ErrUnavailable
	}

	ref := newReference()
	desc := "Consultation request"
	if t := strings.TrimSpace(in.Topic); t != "" {
		desc += ". Topic: " + t
	}
	leadID, err := inquiry.InsertLead(ctx, tx, inquiry.Record{
		Source: "consultation", Reference: ref, Status: "new", CreatedAt: s.now().UTC(),
		Input: inquiry.Input{FullName: in.FullName, Email: in.Email, Description: desc, ContactMethod: "email", Consent: true},
	})
	if err != nil {
		return Booked{}, err
	}
	_, err = tx.ExecContext(ctx, `insert into consultation_requests (reference, inquiry_id, full_name, email, timezone, preferred_start, duration_minutes, topic, consent_at)
		values ($1,$2,$3,$4,$5,$6,$7,nullif($8,''),now())`, ref, leadID, in.FullName, in.Email, in.Timezone, start, cfg.SlotMinutes, strings.TrimSpace(in.Topic))
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return Booked{}, ErrUnavailable
		}
		return Booked{}, err
	}
	if err := tx.Commit(); err != nil {
		return Booked{}, err
	}
	inquiry.ScoreAfterSave(s.DB, leadID)
	res := Booked{Reference: ref, StartsAt: start, EndsAt: start.Add(time.Duration(cfg.SlotMinutes) * time.Minute), Minutes: cfg.SlotMinutes}
	go s.notifyBooked(cfg, in, res)
	return res, nil
}

func clean(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(s))
}

// whenText words a time in two zones, for example "Monday 19 October 2026, 09:00 EAT (your time: ...)".
func whenText(t time.Time, visitorTZ, businessTZ string) string {
	biz, errB := time.LoadLocation(businessTZ)
	vis, errV := time.LoadLocation(visitorTZ)
	if errB != nil {
		biz = time.UTC
	}
	const layout = "Monday 2 January 2006, 15:04 MST"
	if errV != nil || visitorTZ == businessTZ {
		return t.In(biz).Format(layout)
	}
	return fmt.Sprintf("%s (%s in your time zone)", t.In(biz).Format(layout), t.In(vis).Format(layout))
}

func (s Service) send(m email.Message) {
	if s.Sender == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.Sender.Send(ctx, m); err != nil {
		s.Log.Error("consultation email failed", "subject", m.Subject, "err", err)
	}
}

func (s Service) notifyBooked(cfg Config, in BookInput, b Booked) {
	s.send(email.Message{To: in.Email, Subject: "We received your consultation request " + b.Reference, Text: fmt.Sprintf(
		"Hello %s,\n\nThank you for requesting a consultation with PriMus Solutions.\n\nRequested time: %s\nReference: %s\n\nThis time is held for you. We will confirm by email shortly, with the meeting details. If you need to change it, reply to that email.\n",
		clean(in.FullName), whenText(b.StartsAt, in.Timezone, cfg.Timezone), b.Reference)})
	for _, addr := range s.notifyTo() { // one message each, so no recipient sees who else is on the list
		s.send(email.Message{To: addr, Subject: "New consultation request " + b.Reference, Text: fmt.Sprintf(
			"Reference: %s\nWhen: %s\nName: %s\nEmail: %s\nTopic: %s\n\nConfirm or cancel it in the admin dashboard under Consultations.\n",
			b.Reference, whenText(b.StartsAt, cfg.Timezone, cfg.Timezone), clean(in.FullName), clean(in.Email), clean(in.Topic))})
	}
}

// ---- staff side ----

type Row struct {
	ID              string     `json:"id"`
	Reference       string     `json:"reference"`
	FullName        string     `json:"fullName"`
	Email           string     `json:"email"`
	VisitorTimezone string     `json:"visitorTimezone"`
	StartsAt        time.Time  `json:"startsAt"`
	EndsAt          time.Time  `json:"endsAt"`
	Minutes         int        `json:"durationMinutes"`
	Topic           string     `json:"topic"`
	Status          string     `json:"status"`
	MeetingURL      string     `json:"meetingUrl"`
	StaffNote       string     `json:"staffNote"`
	InquiryID       *string    `json:"inquiryId"`
	ConfirmedAt     *time.Time `json:"confirmedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
}

const rowCols = `id, reference, full_name, email, timezone, preferred_start, preferred_start + make_interval(mins => duration_minutes), duration_minutes,
	coalesce(topic,''), status, coalesce(meeting_url,''), coalesce(staff_note,''), inquiry_id, confirmed_at, created_at`

func scanRow(sc interface{ Scan(...any) error }) (Row, error) {
	var r Row
	var inq sql.NullString
	err := sc.Scan(&r.ID, &r.Reference, &r.FullName, &r.Email, &r.VisitorTimezone, &r.StartsAt, &r.EndsAt, &r.Minutes, &r.Topic, &r.Status, &r.MeetingURL, &r.StaffNote, &inq, &r.ConfirmedAt, &r.CreatedAt)
	if inq.Valid {
		r.InquiryID = &inq.String
	}
	return r, err
}

// List returns consultations, soonest first for "upcoming" and newest first otherwise.
func (s Service) List(ctx context.Context, status string, upcoming bool, page, size int) ([]Row, int, error) {
	where, args := []string{"true"}, []any{}
	if status != "" {
		args = append(args, status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	order := "preferred_start desc, id"
	if upcoming {
		where = append(where, "status in ('requested','confirmed') and preferred_start + make_interval(mins => duration_minutes) > now()")
		order = "preferred_start asc, id"
	}
	clause := strings.Join(where, " and ")
	var total int
	if err := s.DB.QueryRowContext(ctx, "select count(*) from consultation_requests where "+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf("select %s from consultation_requests where %s order by %s limit %d offset %d", rowCols, clause, order, size, (page-1)*size), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

var allowed = map[string][]string{"requested": {"confirmed", "cancelled"}, "confirmed": {"completed", "cancelled"}}

// Transition moves a consultation to a new status, and emails the visitor when it is confirmed or cancelled.
func (s Service) Transition(ctx context.Context, id, to, meetingURL, note string) (Row, string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Row{}, "", err
	}
	defer tx.Rollback() //nolint:errcheck
	cur, err := scanRow(tx.QueryRowContext(ctx, "select "+rowCols+" from consultation_requests where id = $1 for update", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Row{}, "", ErrNotFound
	}
	if err != nil {
		return Row{}, "", err
	}
	ok := false
	for _, n := range allowed[cur.Status] {
		ok = ok || n == to
	}
	if !ok {
		return Row{}, cur.Status, ErrBadStatus
	}
	_, err = tx.ExecContext(ctx, `update consultation_requests set status=$2, meeting_url=coalesce(nullif($3,''), meeting_url), staff_note=coalesce(nullif($4,''), staff_note),
		confirmed_at = case when $2 = 'confirmed' then now() else confirmed_at end where id=$1`, id, to, meetingURL, note)
	if err != nil {
		return Row{}, "", err
	}
	updated, err := scanRow(tx.QueryRowContext(ctx, "select "+rowCols+" from consultation_requests where id = $1", id))
	if err != nil {
		return Row{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return Row{}, "", err
	}
	cfg := LoadConfig(ctx, s.DB)
	switch to {
	case "confirmed":
		link := ""
		if updated.MeetingURL != "" {
			link = "\nJoin here: " + updated.MeetingURL + "\n"
		}
		go s.send(email.Message{To: updated.Email, Subject: "Your consultation is confirmed " + updated.Reference, Text: fmt.Sprintf(
			"Hello %s,\n\nYour consultation with PriMus Solutions is confirmed.\n\nWhen: %s\nLength: %d minutes\nReference: %s\n%s\nIf you need to change it, reply to this email.\n",
			clean(updated.FullName), whenText(updated.StartsAt, updated.VisitorTimezone, cfg.Timezone), updated.Minutes, updated.Reference, link)})
	case "cancelled":
		go s.send(email.Message{To: updated.Email, Subject: "Your consultation request " + updated.Reference + " could not go ahead", Text: fmt.Sprintf(
			"Hello %s,\n\nWe are sorry, but we could not keep your consultation on %s.\n\nPlease book another time on our website, or reply to this email and we will help.\n",
			clean(updated.FullName), whenText(updated.StartsAt, updated.VisitorTimezone, cfg.Timezone))})
	}
	return updated, cur.Status, nil
}
