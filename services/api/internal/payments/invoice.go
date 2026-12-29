package payments

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

// Invoice starts payment of one open invoice. The CALLER must already have checked that the person may see it.
func (h Handler) Invoice(w http.ResponseWriter, r *http.Request, invoiceID, payerEmail string) {
	var in struct {
		Method string `json:"method"`
		Phone  string `json:"phone"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil {
		refuse(w, 400, "The request could not be read.")
		return
	}
	var title string
	var amount int
	var waiting bool
	err := h.DB.QueryRowContext(r.Context(), `select number, amount_kes, exists(select 1 from payments p where p.invoice_id = i.id
		and p.status = 'pending' and p.provider = 'mpesa' and p.created_at > now() - interval '90 seconds')
		from project_invoices i where i.id = $1 and i.status = 'open'`, invoiceID).Scan(&title, &amount, &waiting)
	if errors.Is(err, sql.ErrNoRows) {
		refuse(w, 409, "This invoice is not open for payment.")
		return
	}
	if err != nil {
		h.Log.Error("invoice lookup failed", "err", err)
		refuse(w, 502, "We could not start the payment.")
		return
	}
	h.charge(w, r, charge{method: in.Method, phone: in.Phone, email: payerEmail, title: "Invoice " + title, amount: amount,
		waiting: waiting, invoice: sql.NullString{String: invoiceID, Valid: true}, back: "/portal"})
}
