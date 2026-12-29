package portal

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

func (s Service) invoices(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	id := chi.URLParam(r, "id")
	if _, err := s.ProjectFor(r.Context(), c.ID, id); err != nil { // the permission check
		s.fail(w, err)
		return
	}
	var out json.RawMessage
	if err := s.DB.QueryRowContext(r.Context(), `select coalesce(json_agg(json_build_object('id', id, 'number', number, 'description', description,
		'amountKes', amount_kes, 'dueOn', due_on, 'status', status) order by created_at desc), '[]'::json) from project_invoices where project_id = $1`, id).Scan(&out); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

func (s Service) payInvoice(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	var id, project, email string
	err := s.DB.QueryRowContext(r.Context(), `select i.id, i.project_id, (select email from auth.users where id = $2)
		from project_invoices i where i.id::text = $1`, chi.URLParam(r, "id"), c.ID).Scan(&id, &project, &email)
	if err == nil {
		_, err = s.ProjectFor(r.Context(), c.ID, project)
	}
	if err != nil || s.Pay == nil {
		// The same answer for "no such invoice" and "not yours".
		httpx.Error(w, http.StatusNotFound, "not_found", "That invoice was not found.", nil)
		return
	}
	s.Pay(w, r, id, email)
}
