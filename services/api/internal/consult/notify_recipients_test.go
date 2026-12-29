package consult

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/primus-solutions/api/internal/email"
)

type sentLog struct {
	mu sync.Mutex
	to []string
}

func (c *sentLog) Send(_ context.Context, m email.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.to = append(c.to, m.To)
	return nil
}

func book(s Service) {
	s.notifyBooked(Config{Timezone: "UTC"}, BookInput{FullName: "Amina", Email: "client@example.com", Timezone: "UTC", Topic: "A portal"}, Booked{Reference: "CR-TEST", StartsAt: time.Now().Add(48 * time.Hour)})
}

func svc(c *sentLog, fallback string, r func(context.Context) []string) Service {
	return Service{Sender: c, NotifyTo: fallback, Recipients: r, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestConsultationNotificationsGoToEachSavedRecipient(t *testing.T) {
	c := &sentLog{}
	book(svc(c, "env@example.com", func(context.Context) []string { return []string{"a@example.com", "b@example.com"} }))
	if len(c.to) != 3 || c.to[0] != "client@example.com" || c.to[1] != "a@example.com" || c.to[2] != "b@example.com" {
		t.Fatalf("the visitor is confirmed, then each team member gets their own message: %v", c.to)
	}
}

func TestConsultationEmptyListAndDeploymentFallback(t *testing.T) {
	c := &sentLog{}
	book(svc(c, "env@example.com", func(context.Context) []string { return nil }))
	if len(c.to) != 1 {
		t.Fatalf("an empty list sends nothing internal: %v", c.to)
	}
	c2 := &sentLog{}
	book(svc(c2, "env@example.com", nil))
	if len(c2.to) != 2 || c2.to[1] != "env@example.com" {
		t.Fatalf("without a lookup the deployment setting still works: %v", c2.to)
	}
}
