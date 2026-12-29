package inquiry

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/primus-solutions/api/internal/email"
)

type fakeSender struct {
	mu   sync.Mutex
	msgs []email.Message
}

func (f *fakeSender) Send(_ context.Context, m email.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	return nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestNotifySendsConfirmationAndInternal(t *testing.T) {
	fs := &fakeSender{}
	n := EmailNotifier{Sender: fs, NotifyTo: "team@example.com", Log: quiet()}
	n.Notify(Record{Reference: "PM-1", Input: Input{FullName: "Amina\nBcc: x@evil.com", Email: "a@example.com", Description: "Details here."}})
	if len(fs.msgs) != 2 {
		t.Fatalf("want 2 emails, got %d", len(fs.msgs))
	}
	if fs.msgs[0].To != "a@example.com" || fs.msgs[1].To != "team@example.com" {
		t.Fatalf("wrong recipients: %+v", fs.msgs)
	}
	if strings.Contains(fs.msgs[0].Subject, "\n") || strings.Contains(fs.msgs[0].Text, "\nBcc:") {
		t.Fatal("header or line injection not neutralised")
	}
}

func TestNotifySkipsInternalWhenUnset(t *testing.T) {
	fs := &fakeSender{}
	EmailNotifier{Sender: fs, Log: quiet()}.Notify(Record{Reference: "PM-2", Input: Input{Email: "a@example.com"}})
	if len(fs.msgs) != 1 {
		t.Fatalf("want 1 email, got %d", len(fs.msgs))
	}
}

type spyNotifier struct{ ch chan string }

func (s spyNotifier) Notify(r Record) { s.ch <- r.Reference }

func TestHandlerTriggersNotifier(t *testing.T) {
	spy := spyNotifier{ch: make(chan string, 1)}
	h := Handler{Store: &MemoryStore{}, Log: quiet(), Notifier: spy}
	body := `{"fullName":"Amina Otieno","email":"amina@example.com","description":"We need a customer portal for our SME.","consent":true}`
	rr := httptest.NewRecorder()
	h.Create(rr, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	if rr.Code != http.StatusCreated {
		t.Fatalf("code=%d", rr.Code)
	}
	select {
	case ref := <-spy.ch:
		if !strings.HasPrefix(ref, "PM-") {
			t.Fatalf("bad ref %q", ref)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("notifier not called")
	}
}
