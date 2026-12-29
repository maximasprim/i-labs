package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/primus-solutions/api/internal/assistant"
	"github.com/primus-solutions/api/internal/httpx"
)

func (s Service) assistantStatus(w http.ResponseWriter, r *http.Request) {
	if s.AI == nil {
		httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": false}})
		return
	}
	st, err := s.AI.Status(r.Context())
	if err != nil {
		s.Log.Error("assistant status failed", "err", err)
		httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": true, "reachable": false}})
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": true, "reachable": true, "status": st}})
}

// switchProvider changes which LLM provider answers visitors, until the AI service restarts.
func (s Service) switchProvider(w http.ResponseWriter, r *http.Request) {
	if s.AI == nil {
		s.fail(w, httpErr{status: http.StatusServiceUnavailable, code: "assistant_disabled", msg: "The assistant is not connected."})
		return
	}
	var in struct {
		Provider string `json:"provider"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Provider))
	if name != "gemini" && name != "openai" && name != "anthropic" {
		s.fail(w, invalid("Choose gemini, openai or anthropic.", map[string]string{"provider": "Choose gemini, openai or anthropic."}))
		return
	}
	before, _ := s.AI.Status(r.Context())
	from := ""
	for _, p := range before.Providers {
		if p.Primary {
			from = p.Name
		}
	}
	st, err := s.AI.SetProvider(r.Context(), name)
	if errors.Is(err, assistant.ErrRefused) {
		s.fail(w, httpErr{status: http.StatusConflict, code: "provider_not_configured", msg: "That provider has no API key on the AI service, so it cannot be selected.", fields: map[string]string{"provider": "No API key configured."}})
		return
	}
	if err != nil {
		s.Log.Error("provider switch failed", "err", err)
		s.fail(w, httpErr{status: http.StatusBadGateway, code: "assistant_unreachable", msg: "The AI service could not be reached."})
		return
	}
	me := me(r)
	if err := audit(r.Context(), s.DB, me.ID, "assistant.provider_changed", "assistant", "", map[string]string{"from": from, "to": name}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": true, "reachable": true, "status": st}})
}
