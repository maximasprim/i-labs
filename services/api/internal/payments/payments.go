// Package payments takes course fees through M-Pesa (STK push) and Stripe Checkout.
// Nothing a browser or an unsigned callback says is trusted: amounts come from the database,
// M-Pesa results are re-checked with Safaricom, and Stripe events must carry a valid signature.
package payments

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/httpx"
)

type Handler struct {
	DB     *sql.DB
	Log    *slog.Logger
	Sender email.Sender
}

var (
	client  = &http.Client{Timeout: 20 * time.Second}
	phoneRe = regexp.MustCompile(`^254[17]\d{8}$`)
)

func get(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

func mpesaReady() bool {
	for _, k := range []string{"MPESA_CONSUMER_KEY", "MPESA_CONSUMER_SECRET", "MPESA_SHORTCODE", "MPESA_PASSKEY", "MPESA_CALLBACK_SECRET", "API_PUBLIC_URL"} {
		if os.Getenv(k) == "" {
			return false
		}
	}
	return true
}
func stripeReady() bool {
	return os.Getenv("STRIPE_SECRET_KEY") != "" && os.Getenv("STRIPE_WEBHOOK_SECRET") != ""
}

func refuse(w http.ResponseWriter, status int, msg string) {
	code := map[int]string{400: "invalid_request", 404: "not_found", 409: "conflict", 422: "validation_failed", 502: "upstream_error", 503: "unavailable"}[status]
	httpx.Error(w, status, code, msg, nil)
}

func send(req *http.Request, out any) error {
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("provider answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// daraja calls one M-Pesa endpoint with a fresh token and the request password.
func daraja(path string, body map[string]any, out any) error {
	base := get("MPESA_BASE_URL", "https://sandbox.safaricom.co.ke")
	req, err := http.NewRequest("GET", base+"/oauth/v1/generate?grant_type=client_credentials", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(os.Getenv("MPESA_CONSUMER_KEY"), os.Getenv("MPESA_CONSUMER_SECRET"))
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := send(req, &token); err != nil {
		return err
	}
	stamp := time.Now().In(time.FixedZone("EAT", 3*3600)).Format("20060102150405")
	code := os.Getenv("MPESA_SHORTCODE")
	body["BusinessShortCode"], body["Timestamp"] = code, stamp
	body["Password"] = base64.StdEncoding.EncodeToString([]byte(code + os.Getenv("MPESA_PASSKEY") + stamp))
	raw, _ := json.Marshal(body)
	req, err = http.NewRequest("POST", base+path, strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	return send(req, out)
}

// Start begins a payment for a registration. M-Pesa is the default method.
func (h Handler) Start(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reference string `json:"reference"`
		Email     string `json:"email"`
		Method    string `json:"method"`
		Phone     string `json:"phone"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in) != nil {
		refuse(w, 400, "The request could not be read.")
		return
	}
	var regID, title string
	var amount int
	var paid, waiting bool
	err := h.DB.QueryRowContext(r.Context(), `select g.id, c.title, c.price_kes * g.seats,
		exists(select 1 from payments p where p.registration_id = g.id and p.status = 'paid'),
		exists(select 1 from payments p where p.registration_id = g.id and p.status = 'pending' and p.provider = 'mpesa' and p.created_at > now() - interval '90 seconds')
		from course_registrations g join courses c on c.id = g.course_id
		where g.reference = $1 and lower(g.email) = lower($2) and g.status <> 'cancelled'`,
		strings.ToUpper(strings.TrimSpace(in.Reference)), strings.TrimSpace(in.Email)).Scan(&regID, &title, &amount, &paid, &waiting)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		refuse(w, 404, "No open registration matches that reference and email.")
		return
	case err != nil:
		h.Log.Error("payment lookup failed", "err", err)
		refuse(w, 502, "We could not start the payment.")
		return
	case paid:
		refuse(w, 409, "This registration is already paid.")
		return
	}
	h.charge(w, r, charge{method: in.Method, phone: in.Phone, email: in.Email, title: title, amount: amount, waiting: waiting,
		registration: sql.NullString{String: regID, Valid: true}, back: "/pay"})
}

type charge struct {
	method, phone, email, title, back string
	amount                            int
	waiting                           bool
	registration, invoice             sql.NullString
}

func (h Handler) charge(w http.ResponseWriter, r *http.Request, in charge) {
	if in.method == "" {
		in.method = "mpesa"
	}
	phone := strings.NewReplacer(" ", "", "+", "").Replace(in.phone)
	if strings.HasPrefix(phone, "0") {
		phone = "254" + phone[1:]
	}
	switch {
	case in.method != "mpesa" && in.method != "stripe":
		refuse(w, 422, "Choose M-Pesa or card.")
		return
	case in.method == "mpesa" && !phoneRe.MatchString(phone):
		refuse(w, 422, "Enter a Safaricom number such as 0712 345 678.")
		return
	case (in.method == "mpesa" && !mpesaReady()) || (in.method == "stripe" && !stripeReady()):
		refuse(w, 503, "That payment method is not available yet. Please contact us.")
		return
	}
	switch {
	case in.waiting && in.method == "mpesa":
		refuse(w, 409, "A request was just sent to your phone. Wait a moment before trying again.")
		return
	case in.amount <= 0:
		refuse(w, 409, "This course is not payable online. Please contact us.")
		return
	}
	var ref, redirect string
	var err error
	if in.method == "mpesa" {
		var out struct{ CheckoutRequestID string }
		err = daraja("/mpesa/stkpush/v1/processrequest", map[string]any{
			"TransactionType": get("MPESA_TRANSACTION_TYPE", "CustomerPayBillOnline"), "Amount": in.amount, "PartyA": phone,
			"PartyB": get("MPESA_PARTY_B", os.Getenv("MPESA_SHORTCODE")), "PhoneNumber": phone, "AccountReference": "PriMus", "TransactionDesc": "PriMus payment",
			"CallBackURL": os.Getenv("API_PUBLIC_URL") + "/api/v1/payments/mpesa/" + os.Getenv("MPESA_CALLBACK_SECRET"),
		}, &out)
		ref = out.CheckoutRequestID
	} else {
		site := get("PUBLIC_SITE_URL", "http://localhost:3000")
		form := url.Values{"mode": {"payment"}, "customer_email": {in.email}, "success_url": {site + in.back + "?done=1"}, "cancel_url": {site + in.back},
			"line_items[0][quantity]": {"1"}, "line_items[0][price_data][currency]": {"kes"},
			"line_items[0][price_data][unit_amount]": {strconv.Itoa(in.amount * 100)}, "line_items[0][price_data][product_data][name]": {in.title}}
		req, _ := http.NewRequest("POST", get("STRIPE_BASE_URL", "https://api.stripe.com")+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
		req.SetBasicAuth(os.Getenv("STRIPE_SECRET_KEY"), "")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		var out struct{ ID, URL string }
		err = send(req, &out)
		ref, redirect = out.ID, out.URL
	}
	if err == nil && ref == "" {
		err = errors.New("provider gave no reference")
	}
	if err == nil {
		_, err = h.DB.ExecContext(r.Context(), `insert into payments (registration_id, invoice_id, provider, amount_kes, provider_ref) values ($1,$2,$3,$4,$5)`, in.registration, in.invoice, in.method, in.amount, ref)
	}
	if err != nil {
		h.Log.Error("payment start failed", "method", in.method, "err", err)
		refuse(w, 502, "The payment provider did not accept the request. Try again shortly.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: map[string]any{"method": in.method, "amountKes": in.amount, "redirectUrl": redirect}})
}

// settle records a confirmed result once. A paid payment never changes again.
func (h Handler) settle(r *http.Request, ref, status, receipt string) error {
	var to string
	var amount int
	var invoice sql.NullString
	err := h.DB.QueryRowContext(r.Context(), `update payments p set status = $2, receipt = $3, paid_at = case when $2 = 'paid' then now() end
		where provider_ref = $1 and status not in ('paid','refunded')
		returning coalesce((select email from course_registrations g where g.id = p.registration_id), ''), amount_kes, invoice_id`, ref, status, receipt).Scan(&to, &amount, &invoice)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil && status == "paid" && invoice.Valid {
		_, err = h.DB.ExecContext(r.Context(), `update project_invoices set status = 'paid', paid_at = now() where id = $1 and status = 'open'`, invoice.String)
	}
	if err == nil && status == "paid" && !invoice.Valid {
		_, err = h.DB.ExecContext(r.Context(), `update course_registrations set status = 'confirmed' where status = 'new'
			and id = (select registration_id from payments where provider_ref = $1)`, ref)
	}
	if err == nil && status == "paid" && to != "" {
		m := email.Message{To: to, Subject: "Payment received", Text: fmt.Sprintf("We received KES %d. Reference: %s\n", amount, receipt)}
		if e := h.Sender.Send(r.Context(), m); e != nil {
			h.Log.Error("payment receipt email not sent", "err", e)
		}
	}
	return err
}

// MpesaCallback only treats the callback as a hint, then asks Safaricom what happened.
func (h Handler) MpesaCallback(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("MPESA_CALLBACK_SECRET")
	if secret == "" || !hmac.Equal([]byte(chi.URLParam(r, "secret")), []byte(secret)) {
		refuse(w, 404, "Not found.")
		return
	}
	var in struct {
		Body struct {
			StkCallback struct {
				CheckoutRequestID string
				CallbackMetadata  struct {
					Item []struct {
						Name  string
						Value any
					}
				}
			} `json:"stkCallback"`
		}
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in) != nil || in.Body.StkCallback.CheckoutRequestID == "" {
		refuse(w, 400, "Unreadable.")
		return
	}
	cb := in.Body.StkCallback
	var q struct{ ResultCode string }
	if err := daraja("/mpesa/stkpushquery/v1/query", map[string]any{"CheckoutRequestID": cb.CheckoutRequestID}, &q); err != nil || q.ResultCode == "" {
		h.Log.Error("mpesa status check failed", "err", err)
		refuse(w, 502, "Could not confirm.")
		return
	}
	status, receipt := "failed", ""
	if q.ResultCode == "0" {
		status = "paid"
		for _, i := range cb.CallbackMetadata.Item {
			if s, ok := i.Value.(string); ok && i.Name == "MpesaReceiptNumber" {
				receipt = s
			}
		}
	}
	h.answer(w, h.settle(r, cb.CheckoutRequestID, status, receipt))
}

// StripeWebhook accepts only events signed with the webhook secret, no older than five minutes.
func (h Handler) StripeWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil || !signed(body, r.Header.Get("Stripe-Signature"), os.Getenv("STRIPE_WEBHOOK_SECRET"), time.Now()) {
		refuse(w, 400, "Bad signature.")
		return
	}
	var e struct {
		Type string
		Data struct {
			Object struct {
				ID            string
				PaymentStatus string `json:"payment_status"`
			}
		}
	}
	if json.Unmarshal(body, &e) != nil {
		refuse(w, 400, "Unreadable.")
		return
	}
	o := e.Data.Object
	if strings.HasPrefix(e.Type, "checkout.session.") && o.PaymentStatus == "paid" {
		err = h.settle(r, o.ID, "paid", o.ID)
	}
	h.answer(w, err)
}

func (h Handler) answer(w http.ResponseWriter, err error) {
	if err != nil {
		h.Log.Error("payment not recorded", "err", err)
		refuse(w, 502, "Not recorded.") // the provider will try again
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]bool{"received": true}})
}

func signed(body []byte, header, secret string, now time.Time) bool {
	var stamp string
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(part, "=")
		if k == "t" {
			stamp = v
		} else if k == "v1" {
			sigs = append(sigs, v)
		}
	}
	t, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || secret == "" || now.Sub(time.Unix(t, 0)).Abs() > 5*time.Minute {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	for _, s := range sigs {
		if hmac.Equal([]byte(s), []byte(want)) {
			return true
		}
	}
	return false
}
