// Package academy serves the public training catalogue and takes registration requests.
package academy

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/httpx"
)

type Handler struct {
	DB     *sql.DB
	Log    *slog.Logger
	Sender email.Sender
	// Recipients says who on the team hears about a new registration.
	Recipients func(r *http.Request) []string
}

func (h Handler) fail(w http.ResponseWriter, err error) {
	h.Log.Error("academy request failed", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
}

// List returns published courses with their upcoming dates.
func (h Handler) List(w http.ResponseWriter, r *http.Request) {
	var out json.RawMessage
	err := h.DB.QueryRowContext(r.Context(), `select coalesce(json_agg(json_build_object(
		'slug', c.slug, 'title', c.title, 'summary', c.summary, 'description', c.description, 'objectives', c.objectives,
		'format', c.format, 'priceLabel', c.price_label, 'instructorName', c.instructor_name, 'instructorBio', c.instructor_bio,
		'sessions', coalesce((select json_agg(json_build_object('id', s.id, 'startsAt', s.starts_at, 'location', s.location) order by s.starts_at)
			from course_sessions s where s.course_id = c.id and s.starts_at > now()), '[]'::json)
		) order by c.title), '[]'::json) from courses c where c.status = 'published'`).Scan(&out)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

type registration struct {
	CourseSlug   string `json:"courseSlug"`
	SessionID    string `json:"sessionId"`
	FullName     string `json:"fullName"`
	Email        string `json:"email"`
	Organisation string `json:"organisation"`
	Seats        int    `json:"seats"`
	Message      string `json:"message"`
	Consent      bool   `json:"consent"`
	Website      string `json:"website"` // honeypot
}

func (in *registration) validate() map[string]string {
	f := map[string]string{}
	in.FullName, in.Email = strings.TrimSpace(in.FullName), strings.TrimSpace(in.Email)
	if n := utf8.RuneCountInString(in.FullName); n < 2 || n > 120 {
		f["fullName"] = "Enter your name."
	}
	if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email || len(in.Email) > 200 {
		f["email"] = "Enter a valid email address."
	}
	if utf8.RuneCountInString(in.Organisation) > 160 {
		f["organisation"] = "That is too long."
	}
	if in.Seats < 1 || in.Seats > 500 {
		f["seats"] = "Enter between 1 and 500 places."
	}
	if utf8.RuneCountInString(in.Message) > 2000 {
		f["message"] = "Keep this under 2000 characters."
	}
	if !in.Consent {
		f["consent"] = "Please agree so we can contact you."
	}
	return f
}

// Register stores a request for places. A place is not held until the team confirms it.
func (h Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in registration
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request could not be read.", nil)
		return
	}
	raw := make([]byte, 5)
	_, _ = rand.Read(raw)
	ref := "TR-" + strings.ToUpper(hex.EncodeToString(raw))
	done := func() {
		httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: map[string]string{"reference": ref}})
	}
	if in.Website != "" { // a bot filled the hidden field: say nothing useful
		done()
		return
	}
	if f := in.validate(); len(f) > 0 {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", f)
		return
	}
	ctx := r.Context()
	var courseID, sessionID sql.NullString
	title := "Corporate training request"
	if in.CourseSlug != "" {
		err := h.DB.QueryRowContext(ctx, `select id, title from courses where slug = $1 and status = 'published'`, in.CourseSlug).Scan(&courseID, &title)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", map[string]string{"courseSlug": "That course is not open."})
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
	}
	if in.SessionID != "" {
		err := h.DB.QueryRowContext(ctx, `select id from course_sessions where id::text = $1 and course_id = $2 and starts_at > now()`, in.SessionID, courseID).Scan(&sessionID)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", map[string]string{"sessionId": "That date is not available."})
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
	}
	if _, err := h.DB.ExecContext(ctx, `insert into course_registrations (reference, course_id, session_id, full_name, email, organisation, seats, message, consent_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,now())`, ref, courseID, sessionID, in.FullName, in.Email, in.Organisation, in.Seats, in.Message); err != nil {
		h.fail(w, err)
		return
	}
	msgs := []email.Message{{To: in.Email, Subject: "We received your training request " + ref,
		Text: "Thank you. We received your request (" + title + "). Your place is not confirmed until we contact you.\n\nReference: " + ref + "\n"}}
	for _, to := range h.Recipients(r) {
		msgs = append(msgs, email.Message{To: to, Subject: "New training registration " + ref, Text: "A new training registration arrived for " + title + ". Reference: " + ref + "\n"})
	}
	for _, m := range msgs {
		if err := h.Sender.Send(ctx, m); err != nil {
			h.Log.Error("training email not sent", "reference", ref, "err", err)
		}
	}
	done()
}

// Certificate lets anyone holding a certificate number check it. It shows only what is printed on it.
func (h Handler) Certificate(w http.ResponseWriter, r *http.Request) {
	var out json.RawMessage
	err := h.DB.QueryRowContext(r.Context(), `select json_build_object('number', number, 'fullName', full_name, 'course', course_title,
		'approver', approver_name, 'issuedAt', issued_at, 'revoked', revoked_at is not null) from certificates where number = $1`,
		strings.ToUpper(chi.URLParam(r, "number"))).Scan(&out)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "not_found", "No certificate has that number.", nil)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}
