package admin

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/payments"
)

var mpesaCodeRe = regexp.MustCompile(`^[A-Z0-9]{8,15}$`)

func (s Service) listPayments(w http.ResponseWriter, r *http.Request) {
	s.jsonList(w, r, `select coalesce(json_agg(t order by t."createdAt" desc), '[]'::json) from (
		select p.id, p.provider, p.amount_kes as "amountKes", p.status, p.receipt, p.refund_ref as "refundRef", p.created_at as "createdAt",
		coalesce(i.number, g.reference, '') as "paidFor"
		from payments p left join project_invoices i on i.id = p.invoice_id left join course_registrations g on g.id = p.registration_id
		where p.status in ('paid','refunded') order by p.created_at desc limit 500) t`)
}

// refundPayment returns a card payment through Stripe. M-Pesa money is sent back by the owner in M-Pesa first,
// and the confirmation code is recorded here. Either way the invoice is voided or the registration cancelled.
func (s Service) refundPayment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MpesaCode string `json:"mpesaCode"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	var provider, ref string
	err := s.DB.QueryRowContext(ctx, `select provider, coalesce(provider_ref, '') from payments where id = $1 and status = 'paid'`, id).Scan(&provider, &ref)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	code := strings.ToUpper(strings.TrimSpace(in.MpesaCode))
	if provider == "stripe" {
		if code, err = payments.RefundStripe(ctx, ref, id); err != nil {
			s.Log.Error("card refund failed", "payment", id, "err", err)
			s.fail(w, httpErr{status: http.StatusBadGateway, code: "upstream_error", msg: "Stripe did not refund this payment. Check the Stripe dashboard."})
			return
		}
	} else if !mpesaCodeRe.MatchString(code) {
		msg := "Send the money back in M-Pesa first, then enter its confirmation code."
		s.fail(w, invalid(msg, map[string]string{"mpesaCode": msg}))
		return
	}
	// One statement, so the payment and what it paid for change together.
	_, err = s.DB.ExecContext(ctx, `with p as (
			update payments set status = 'refunded', refund_ref = $2, refunded_at = now() where id = $1 and status = 'paid' returning invoice_id, registration_id),
		i as (update project_invoices set status = 'void', paid_at = null where id in (select invoice_id from p) returning 1)
		update course_registrations set status = 'cancelled' where id in (select registration_id from p)`, id, code)
	if err == nil {
		err = audit(ctx, s.DB, me(r).ID, "payment.refunded", "payment", id, map[string]any{})
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]string{"id": id}})
}

// attachmentText shows the words inside an attached PDF, Word or text file. Nothing is stored or sent to a language model.
func (s Service) attachmentText(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	if s.Files == nil {
		s.fail(w, filesOff())
		return
	}
	if s.AI == nil {
		s.fail(w, httpErr{status: http.StatusServiceUnavailable, code: "unavailable", msg: "The AI service is not connected."})
		return
	}
	f, err := s.Files.Open(r.Context(), id)
	if errors.Is(err, attachment.ErrNotFound) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	defer f.Body.Close()
	data, err := io.ReadAll(io.LimitReader(f.Body, 12<<20))
	if err == nil {
		err = audit(r.Context(), s.DB, me(r).ID, "attachment.text_read", "lead", f.InquiryID, map[string]string{"attachment": f.ID})
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	text, err := s.AI.Extract(r.Context(), f.Name, base64.StdEncoding.EncodeToString(data))
	if err != nil {
		s.fail(w, httpErr{status: http.StatusUnprocessableEntity, code: "validation_failed", msg: "No text could be read from this file."})
		return
	}
	out, _ := json.Marshal(map[string]string{"text": text})
	w.Header().Set("Cache-Control", "private, no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: json.RawMessage(out)})
}
