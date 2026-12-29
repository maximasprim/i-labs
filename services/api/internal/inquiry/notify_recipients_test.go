package inquiry

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/primus-solutions/api/internal/email"
)

type capture struct {
	mu   sync.Mutex
	sent []email.Message
}

func (c *capture) Send(_ context.Context, m email.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, m)
	return nil
}

func (c *capture) to() []string {
	var out []string
	for _, m := range c.sent {
		out = append(out, m.To)
	}
	return out
}

func rec() Record {
	return Record{Reference: "PM-TEST", Input: Input{FullName: "Amina", Email: "client@example.com", Description: "A portal for our clinics."}}
}

func notifier(c *capture, fallback string, r func(context.Context) []string) EmailNotifier {
	return EmailNotifier{Sender: c, NotifyTo: fallback, Recipients: r, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestEveryRecipientGetsTheirOwnMessage(t *testing.T) {
	c := &capture{}
	notifier(c, "env@example.com", func(context.Context) []string { return []string{"a@example.com", "b@example.com"} }).Notify(rec())
	got := c.to()
	if len(got) != 3 || got[0] != "client@example.com" || got[1] != "a@example.com" || got[2] != "b@example.com" {
		t.Fatalf("the client is confirmed, then each team member gets a separate message (the saved list replaces the deployment one): %v", got)
	}
}

func TestAnEmptyListSendsNoInternalMessage(t *testing.T) {
	c := &capture{}
	notifier(c, "env@example.com", func(context.Context) []string { return nil }).Notify(rec())
	if got := c.to(); len(got) != 1 || got[0] != "client@example.com" {
		t.Fatalf("only the client confirmation expected: %v", got)
	}
}

func TestWithoutALookupTheDeploymentSettingStillWorks(t *testing.T) {
	c := &capture{}
	notifier(c, "env@example.com", nil).Notify(rec())
	if got := c.to(); len(got) != 2 || got[1] != "env@example.com" {
		t.Fatalf("%v", got)
	}
	c2 := &capture{}
	notifier(c2, "", nil).Notify(rec())
	if len(c2.to()) != 1 {
		t.Fatalf("nothing configured: only the confirmation: %v", c2.to())
	}
}
