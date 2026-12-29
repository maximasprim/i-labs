package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/consult"
	"github.com/primus-solutions/api/internal/httpx"
)

func (s Service) listConsultations(w http.ResponseWriter, r *http.Request) {
	if s.Consult == nil {
		s.fail(w, httpErr{status: http.StatusServiceUnavailable, code: "consultations_disabled", msg: "Consultations are not configured."})
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "requested" && status != "confirmed" && status != "completed" && status != "cancelled" {
		s.fail(w, invalid("Unknown status.", map[string]string{"status": "Unknown status."}))
		return
	}
	page, size := paging(r)
	rows, total, err := s.Consult.List(r.Context(), status, r.URL.Query().Get("upcoming") == "true", page, size)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: rows, Meta: pageMeta{page, size, total}})
}

// updateConsultation confirms, cancels or completes a consultation. Confirming and cancelling email the visitor.
func (s Service) updateConsultation(w http.ResponseWriter, r *http.Request) {
	if s.Consult == nil {
		s.fail(w, httpErr{status: http.StatusServiceUnavailable, code: "consultations_disabled", msg: "Consultations are not configured."})
		return
	}
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var in struct {
		Status     string `json:"status"`
		MeetingURL string `json:"meetingUrl"`
		Note       string `json:"note"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	p := problems{}
	if in.Status != "confirmed" && in.Status != "cancelled" && in.Status != "completed" {
		p["status"] = "Choose confirmed, cancelled or completed."
	}
	httpURL(p, "meetingUrl", strings.TrimSpace(in.MeetingURL), true)
	if len([]rune(in.Note)) > 500 {
		p["note"] = "Keep the note under 500 characters."
	}
	if err := p.err(); err != nil {
		s.fail(w, err)
		return
	}
	row, from, err := s.Consult.Transition(r.Context(), id, in.Status, strings.TrimSpace(in.MeetingURL), strings.TrimSpace(in.Note))
	switch {
	case errors.Is(err, consult.ErrNotFound):
		s.fail(w, notFound())
		return
	case errors.Is(err, consult.ErrBadStatus):
		s.fail(w, httpErr{status: http.StatusConflict, code: "bad_transition", msg: "A " + from + " consultation cannot be changed to " + in.Status + "."})
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	me := me(r)
	if err := audit(r.Context(), s.DB, me.ID, "consultation."+in.Status, "consultation", id, map[string]string{"from": from, "to": in.Status}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: row})
}

func (s Service) getAvailability(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"config": consult.LoadConfig(r.Context(), s.DB), "defaults": consult.DefaultConfig()}})
}

// putAvailability sets when visitors can book. Only owners and admins can open or close booking.
func (s Service) putAvailability(w http.ResponseWriter, r *http.Request) {
	var cfg consult.Config
	if err := decode(r, w, &cfg); err != nil {
		s.fail(w, err)
		return
	}
	if cfg.Weekly == nil {
		cfg.Weekly = map[string][]consult.Window{}
	}
	if cfg.BlackoutDates == nil {
		cfg.BlackoutDates = []string{}
	}
	if err := cfg.Validate(); err != nil {
		s.fail(w, invalid(err.Error(), nil))
		return
	}
	if err := consult.SaveConfig(r.Context(), s.DB, cfg); err != nil {
		s.fail(w, err)
		return
	}
	me := me(r)
	if err := audit(r.Context(), s.DB, me.ID, "consultation.availability_changed", "consultation", "", map[string]any{"enabled": cfg.Enabled}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"config": cfg}})
}
