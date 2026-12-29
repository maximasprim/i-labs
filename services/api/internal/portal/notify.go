package portal

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/primus-solutions/api/internal/email"
)

// Notifier emails people when something new happens on a project. An email only says THAT something is new, in a few fixed words,
// and links to the page: it never carries message text, document names or anything a client or staff member wrote, so a notification
// forwarded or read over a shoulder reveals nothing. It is sent after the change has committed, never inside the transaction, and a
// failure only means no email: the change itself stands. Nil is safe: nothing is sent.
type Notifier struct {
	DB      *sql.DB
	Sender  email.Sender
	SiteURL string
	Log     *slog.Logger
	// Fallback supplies the team addresses to use when a project has no project manager with an email (the saved notification
	// recipients, else the deployment setting). Optional.
	Fallback func(ctx context.Context) []string
}

// What happened, in the fixed words used in the email.
const (
	EvUpdate          = "A progress update was published."
	EvAwaiting        = "A milestone is waiting for your approval."
	EvDocument        = "A document was shared with you."
	EvDocumentAwait   = "A document is waiting for your approval."
	EvStaffMessage    = "The project team posted a message."
	EvChangeDecided   = "Your change request has an answer."
	EvClientApproved  = "A client approved a milestone."
	EvClientDocument  = "A client approved a document."
	EvClientMessage   = "A client posted a message."
	EvChangeSubmitted = "A client submitted a change request."
	EvChangeWithdrawn = "A client withdrew a change request."
)

func (n *Notifier) base() string { return strings.TrimRight(n.SiteURL, "/") }

func (n *Notifier) send(to []string, subject, text string) {
	if n == nil || n.Sender == nil || len(to) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for _, addr := range to { // one message each, so nobody sees who else was told
			if err := n.Sender.Send(ctx, email.Message{To: addr, Subject: subject, Text: text}); err != nil && n.Log != nil {
				n.Log.Error("portal notification failed", "err", err)
			}
		}
	}()
}

func (n *Notifier) projectName(ctx context.Context, projectID string) string {
	var name string
	_ = n.DB.QueryRowContext(ctx, `select name from client_projects where id = $1`, projectID).Scan(&name)
	return name
}

// Clients tells every active member of the project's organization (active membership, active account, active organization).
func (n *Notifier) Clients(projectID, event string) {
	if n == nil || n.DB == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := n.DB.QueryContext(ctx, `select distinct lower(u.email) from client_projects p
		join organization_members m on m.org_id = p.org_id and m.is_active
		join client_accounts a on a.id = m.user_id and a.is_active
		join organizations o on o.id = p.org_id and o.status = 'active'
		join auth.users u on u.id = m.user_id
		where p.id = $1 and u.email is not null`, projectID)
	if err != nil {
		return
	}
	defer rows.Close()
	var to []string
	for rows.Next() {
		var e string
		if rows.Scan(&e) == nil {
			to = append(to, e)
		}
	}
	name := n.projectName(ctx, projectID)
	n.send(to, "News on your project", fmt.Sprintf("There is news on your project \"%s\" in the client portal.\n\n%s\n\nOpen the portal to see it:\n%s/portal/projects/%s\n", name, event, n.base(), projectID))
}

// Staff tells the project's manager, or the team's fallback addresses when it has none.
func (n *Notifier) Staff(projectID, event string) {
	if n == nil || n.DB == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var to []string
	var mgr sql.NullString
	if err := n.DB.QueryRowContext(ctx, `select lower(u.email) from client_projects p join profiles f on f.id = p.manager_id and f.is_active
		join auth.users u on u.id = f.id where p.id = $1`, projectID).Scan(&mgr); err == nil && mgr.Valid && mgr.String != "" {
		to = []string{mgr.String}
	} else if n.Fallback != nil {
		to = n.Fallback(ctx)
	}
	name := n.projectName(ctx, projectID)
	n.send(to, "Client activity on a project", fmt.Sprintf("There is new client activity on \"%s\".\n\n%s\n\nOpen it in the admin area:\n%s/admin/clients/projects/%s\n", name, event, n.base(), projectID))
}
