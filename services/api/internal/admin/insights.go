package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/assistant"
	"github.com/primus-solutions/api/internal/httpx"
)

// leadInsights asks the AI service for a summary, suggested services and a draft follow-up for one lead.
// Staff trigger it deliberately. Only the project request is sent: never the person's name, email,
// organization or country, and contact details typed into the message are removed first.
func (s Service) leadInsights(w http.ResponseWriter, r *http.Request) {
	if s.AI == nil {
		s.fail(w, httpErr{status: http.StatusServiceUnavailable, code: "assistant_disabled", msg: "The AI assistant is not connected, so drafts are not available."})
		return
	}
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var (
		desc, source              string
		budget, timeline, service sql.NullString
		category                  sql.NullString
		consult                   sql.NullBool
		answers                   []byte
	)
	err := s.DB.QueryRowContext(r.Context(), `select i.description, i.source, i.budget_range, i.timeline, i.service_slug, b.category, b.request_consultation, b.answers
		from project_inquiries i left join project_briefs b on b.inquiry_id = i.id where i.id = $1`, id).Scan(&desc, &source, &budget, &timeline, &service, &category, &consult, &answers)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}

	in := assistant.LeadInput{BudgetRange: budget.String, Timeline: timeline.String, ServiceSlug: service.String, Category: category.String, Consultation: consult.Bool,
		Features: []string{}, Platforms: []string{}, Integrations: []string{}, Source: "website"}
	switch {
	case strings.HasPrefix(source, "assistant_brief"):
		in.Source = "assistant_brief"
	case strings.HasPrefix(source, "project_builder"):
		in.Source = "project_builder"
	}
	if category.Valid && len(answers) > 0 {
		var a struct {
			Features, Platforms, Integrations []string
			Objectives, Audience, Extra       string
		}
		if json.Unmarshal(answers, &a) == nil {
			desc = strings.TrimSpace(a.Objectives + "\n" + a.Extra)
			in.Audience = assistant.ScrubContact(a.Audience)
			in.Features, in.Platforms, in.Integrations = a.Features, a.Platforms, a.Integrations
		}
	}
	in.Description = assistant.ScrubContact(desc)
	if len([]rune(in.Description)) > 2500 {
		in.Description = string([]rune(in.Description)[:2500])
	}
	if len([]rune(in.Audience)) > 500 {
		in.Audience = string([]rune(in.Audience)[:500])
	}
	in.Features, in.Platforms, in.Integrations = capList(in.Features, 20), capList(in.Platforms, 10), capList(in.Integrations, 12)

	out, err := s.AI.LeadInsights(r.Context(), in)
	if err != nil {
		s.Log.Error("lead insights failed", "err", err)
		s.fail(w, httpErr{status: http.StatusBadGateway, code: "assistant_unreachable", msg: "The AI service could not prepare a draft right now."})
		return
	}
	me := me(r)
	if err := audit(r.Context(), s.DB, me.ID, "lead.ai_insights_generated", "lead", id, map[string]string{"mode": out.Mode}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

func capList(in []string, n int) []string {
	out := []string{}
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" && len([]rune(v)) <= 80 && len(out) < n {
			out = append(out, v)
		}
	}
	return out
}
