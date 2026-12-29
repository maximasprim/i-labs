package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

type Message struct {
	To      string
	Subject string
	Text    string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

// LogSender is the development fallback. It never logs message bodies or addresses.
type LogSender struct{ Log *slog.Logger }

func (l LogSender) Send(_ context.Context, m Message) error {
	l.Log.Info("email (dev, not sent)", "subject", m.Subject)
	return nil
}

// ResendSender sends through the Resend HTTP API.
type ResendSender struct {
	APIKey string
	From   string
	Client *http.Client
	URL    string // defaults to Resend's endpoint; overridable for tests
}

func (r ResendSender) Send(ctx context.Context, m Message) error {
	url := r.URL
	if url == "" {
		url = "https://api.resend.com/emails"
	}
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	body, _ := json.Marshal(map[string]any{"from": r.From, "to": []string{m.To}, "subject": m.Subject, "text": m.Text})
	// One key for all attempts, so Resend does not deliver a retried message twice.
	raw := make([]byte, 16)
	rand.Read(raw)
	key := hex.EncodeToString(raw)
	var err error
	for attempt := 0; ; attempt++ {
		var retry bool
		retry, err = r.post(ctx, client, url, key, body)
		if err == nil || !retry || attempt == 2 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
		}
	}
}

// post makes one attempt and says whether a failure is worth retrying.
func (r ResendSender) post(ctx context.Context, client *http.Client, url, key string, body []byte) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return resp.StatusCode == 429 || resp.StatusCode >= 500, fmt.Errorf("email provider returned status %d", resp.StatusCode)
	}
	return false, nil
}
