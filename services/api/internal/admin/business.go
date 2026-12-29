package admin

import (
	"encoding/json"
	"net/http"

	"github.com/primus-solutions/api/internal/httpx"
)

// Months are Nairobi calendar months. "receivedKes" is confirmed online payments plus invoices staff marked paid by hand.
const businessSQL = `
with months as (
  select generate_series(date_trunc('month', now() at time zone 'Africa/Nairobi') - interval '11 months',
    date_trunc('month', now() at time zone 'Africa/Nairobi'), interval '1 month') as m),
money as (
  select paid_at as at, amount_kes from payments where status = 'paid'
  union all
  select i.paid_at, i.amount_kes from project_invoices i where i.status = 'paid'
    and not exists (select 1 from payments p where p.invoice_id = i.id and p.status = 'paid'))
select json_build_object(
  'months', (select json_agg(json_build_object('month', to_char(m, 'YYYY-MM'),
    'inquiries', (select count(*) from project_inquiries x where date_trunc('month', x.created_at at time zone 'Africa/Nairobi') = m),
    'consultations', (select count(*) from consultation_requests x where date_trunc('month', x.created_at at time zone 'Africa/Nairobi') = m),
    'registrations', (select count(*) from course_registrations x where date_trunc('month', x.created_at at time zone 'Africa/Nairobi') = m),
    'invoicedKes', (select coalesce(sum(amount_kes), 0) from project_invoices x where x.status <> 'void' and date_trunc('month', x.created_at at time zone 'Africa/Nairobi') = m),
    'receivedKes', (select coalesce(sum(amount_kes), 0) from money x where date_trunc('month', x.at at time zone 'Africa/Nairobi') = m)
  ) order by m) from months),
  'outstandingKes', (select coalesce(sum(amount_kes), 0) from project_invoices where status = 'open'),
  'overdueKes', (select coalesce(sum(amount_kes), 0) from project_invoices where status = 'open' and due_on < (now() at time zone 'Africa/Nairobi')::date))`

func (s Service) businessReport(w http.ResponseWriter, r *http.Request) {
	var out json.RawMessage
	if err := s.DB.QueryRowContext(r.Context(), businessSQL).Scan(&out); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}
