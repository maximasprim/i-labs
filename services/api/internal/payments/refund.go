package payments

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// RefundStripe returns a whole card payment. The idempotency key makes a repeated click harmless.
func RefundStripe(ctx context.Context, sessionID, paymentID string) (string, error) {
	if os.Getenv("STRIPE_SECRET_KEY") == "" {
		return "", errors.New("stripe is not configured")
	}
	base := get("STRIPE_BASE_URL", "https://api.stripe.com")
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/v1/checkout/sessions/"+url.PathEscape(sessionID), nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(os.Getenv("STRIPE_SECRET_KEY"), "")
	var session struct {
		Intent string `json:"payment_intent"`
	}
	if err := send(req, &session); err != nil || session.Intent == "" {
		return "", errors.New("could not find the card payment")
	}
	req, err = http.NewRequestWithContext(ctx, "POST", base+"/v1/refunds", strings.NewReader(url.Values{"payment_intent": {session.Intent}}.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(os.Getenv("STRIPE_SECRET_KEY"), "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", "refund-"+paymentID)
	var out struct{ ID string }
	if err := send(req, &out); err != nil || out.ID == "" {
		return "", errors.New("stripe did not accept the refund")
	}
	return out.ID, nil
}
