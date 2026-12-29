package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

func (s Service) listInvoices(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var out json.RawMessage
	err := s.DB.QueryRowContext(r.Context(), `select coalesce(json_agg(json_build_object('id', id, 'number', number, 'description', description,
		'amountKes', amount_kes, 'dueOn', due_on, 'status', status) order by created_at desc), '[]'::json) from project_invoices where project_id = $1`, id).Scan(&out)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

func (s Service) createInvoice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Description string `json:"description"`
		AmountKES   int    `json:"amountKes"`
		DueOn       string `json:"dueOn"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if _, err := time.Parse("2006-01-02", in.DueOn); err != nil || strings.TrimSpace(in.Description) == "" || len(in.Description) > 500 || in.AmountKES < 1 || in.AmountKES > 10_000_000 {
		msg := "Enter a description, an amount in shillings and a due date."
		s.fail(w, invalid(msg, map[string]string{"amountKes": msg}))
		return
	}
	s.addToCourse(w, r, "invoice.created", `insert into project_invoices (project_id, description, amount_kes, due_on)
		select id, $2, $3, $4::date from client_projects where id::text = $1 returning id`, in.Description, in.AmountKES, in.DueOn)
}

// setInvoice records a payment received outside the platform, or voids an invoice. Only open invoices change.
func (s Service) setInvoice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Status != "paid" && in.Status != "void" {
		s.fail(w, invalid("Choose paid or void.", map[string]string{"status": "Choose paid or void."}))
		return
	}
	s.academyExec("invoice."+in.Status, `update project_invoices set status = $2, paid_at = case when $2 = 'paid' then now() end where id = $1 and status = 'open'`, in.Status)(w, r)
}
