package inquiry

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/primus-solutions/api/internal/email"
)

type Notifier interface {
	Notify(rec Record)
}

// EmailNotifier sends a confirmation to the client and an internal notification to the team.
type EmailNotifier struct {
	Sender   email.Sender
	NotifyTo string // internal recipient; skipped when empty
	// Recipients, when set, decides who gets the internal notification each time (staff can change the list at any moment).
	// It replaces NotifyTo; return an empty list to send none.
	Recipients func(context.Context) []string
	Log        *slog.Logger
}

func (n EmailNotifier) recipients(ctx context.Context) []string {
	if n.Recipients != nil {
		return n.Recipients(ctx)
	}
	if n.NotifyTo != "" {
		return []string{n.NotifyTo}
	}
	return nil
}

func clean(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(s))
}

func (n EmailNotifier) Notify(rec Record) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	in := rec.Input

	confirm := email.Message{
		To:      in.Email,
		Subject: "We received your inquiry " + rec.Reference,
		Text: fmt.Sprintf("Hello %s,\n\nThank you for contacting PriMus Solutions. Your reference is %s.\n"+
			"Our team will review your brief and reply by %s.\n\nThis is an automated confirmation, not a quote.\n",
			clean(in.FullName), rec.Reference, methodLabel(in.ContactMethod)),
	}
	if err := n.Sender.Send(ctx, confirm); err != nil {
		n.Log.Error("confirmation email failed", "reference", rec.Reference, "err", err)
	}

	to := n.recipients(ctx)
	if len(to) == 0 {
		return
	}
	body := email.Message{
		Subject: "New inquiry " + rec.Reference,
		Text: fmt.Sprintf("Reference: %s\nName: %s\nEmail: %s\nOrganization: %s\nCountry: %s\nService: %s\nBudget: %s\nTimeline: %s\nContact method: %s\n\n%s\n",
			rec.Reference, clean(in.FullName), clean(in.Email), clean(in.Organization), clean(in.Country),
			clean(in.ServiceSlug), clean(in.BudgetRange), clean(in.Timeline), methodLabel(in.ContactMethod), in.Description+attachmentNote(len(in.AttachmentIDs))),
	}
	for _, addr := range to { // one message each, so no recipient sees who else is on the list
		internal := body
		internal.To = addr
		if err := n.Sender.Send(ctx, internal); err != nil {
			n.Log.Error("internal notification failed", "reference", rec.Reference, "err", err)
		}
	}
}

func methodLabel(m string) string {
	switch m {
	case "phone":
		return "phone"
	case "whatsapp":
		return "WhatsApp"
	default:
		return "email"
	}
}

// attachmentNote tells the team that files came with the inquiry. It never names or links them: files are only opened by
// signed-in staff, from the lead in the admin area.
func attachmentNote(n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return "\n\nThe visitor attached 1 file. Open the lead in the admin area to download it."
	default:
		return fmt.Sprintf("\n\nThe visitor attached %d files. Open the lead in the admin area to download them.", n)
	}
}
