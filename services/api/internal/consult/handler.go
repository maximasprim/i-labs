package consult

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/primus-solutions/api/internal/httpx"
)

type Handler struct{ Service Service }

func (h Handler) Config(w http.ResponseWriter, r *http.Request) {
	cfg := LoadConfig(r.Context(), h.Service.DB)
	w.Header().Set("Cache-Control", "public, max-age=30")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": cfg.Enabled, "businessTimezone": cfg.Timezone, "slotMinutes": cfg.SlotMinutes, "maxDaysAhead": cfg.MaxDaysAhead}})
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// Slots lists bookable start times for a range of UTC dates (at most 14 days).
func (h Handler) Slots(w http.ResponseWriter, r *http.Request) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	from, to := today, today.AddDate(0, 0, 7)
	if v := r.URL.Query().Get("from"); v != "" {
		d, ok := parseDate(v)
		if !ok {
			httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Dates must look like 2026-10-31.", map[string]string{"from": "Invalid date."})
			return
		}
		from = d
		to = from.AddDate(0, 0, 7)
	}
	if v := r.URL.Query().Get("to"); v != "" {
		d, ok := parseDate(v)
		if !ok {
			httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Dates must look like 2026-10-31.", map[string]string{"to": "Invalid date."})
			return
		}
		to = d.AddDate(0, 0, 1)
	}
	if !to.After(from) || to.Sub(from) > 15*24*time.Hour {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Ask for 1 to 14 days at a time.", map[string]string{"to": "Ask for 1 to 14 days at a time."})
		return
	}
	cfg, slots, err := h.Service.Slots(r.Context(), from, to)
	if err != nil {
		h.Service.Log.Error("slots failed", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
		return
	}
	out := make([]string, 0, len(slots))
	for _, s := range slots {
		out = append(out, s.Format(time.RFC3339))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": cfg.Enabled, "slots": out, "businessTimezone": cfg.Timezone, "slotMinutes": cfg.SlotMinutes}})
}

type bookRequest struct {
	FullName string `json:"fullName"`
	Email    string `json:"email"`
	Topic    string `json:"topic"`
	StartsAt string `json:"startsAt"`
	Timezone string `json:"timezone"`
	Consent  bool   `json:"consent"`
	Website  string `json:"website"` // honeypot
}

func (h Handler) Book(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var in bookRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	if in.Website != "" { // bots: pretend it worked, store nothing
		httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: Booked{Reference: newReference()}})
		return
	}
	errs := map[string]string{}
	if n := utf8.RuneCountInString(strings.TrimSpace(in.FullName)); n < 2 || n > 120 {
		errs["fullName"] = "Enter your full name."
	}
	if _, err := mail.ParseAddress(in.Email); err != nil || len(in.Email) > 200 {
		errs["email"] = "Enter a valid email address."
	}
	if utf8.RuneCountInString(in.Topic) > 500 {
		errs["topic"] = "Keep this under 500 characters."
	}
	if !in.Consent {
		errs["consent"] = "Please agree to the privacy notice so we can respond."
	}
	start, err := time.Parse(time.RFC3339, in.StartsAt)
	if err != nil {
		errs["startsAt"] = "Choose a time."
	}
	tz := in.Timezone
	if _, err := time.LoadLocation(tz); tz == "" || len(tz) > 64 || err != nil {
		errs["timezone"] = "Choose your time zone."
	}
	if len(errs) > 0 {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", errs)
		return
	}
	booked, err := h.Service.Book(r.Context(), BookInput{FullName: strings.TrimSpace(in.FullName), Email: strings.TrimSpace(in.Email), Topic: in.Topic, Timezone: tz, StartsAt: start})
	switch {
	case errors.Is(err, ErrDisabled):
		httpx.Error(w, http.StatusServiceUnavailable, "booking_closed", "Consultation booking is not open right now. Please use the project form.", nil)
	case errors.Is(err, ErrUnavailable):
		httpx.Error(w, http.StatusConflict, "slot_unavailable", "Sorry, that time was just taken. Please choose another.", map[string]string{"startsAt": "That time is no longer available."})
	case err != nil:
		h.Service.Log.Error("booking failed", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "We could not save your booking. Please try again.", nil)
	default:
		h.Service.Log.Info("consultation booked", "reference", booked.Reference)
		httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: booked})
	}
}
