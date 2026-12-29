package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/settings"
)

// deleteLead permanently erases one inquiry and what hangs off it (notes, history, brief, consent, consultations,
// attachments). The audit entry holds no personal data. Emails already sent and backups are not touched.
func (s Service) deleteLead(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	var locked string
	err = tx.QueryRowContext(ctx, `select id from project_inquiries where id = $1 for update`, id).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	// Consultations only lose their link when a lead goes, so they are removed by name.
	for _, q := range []string{`delete from consultation_requests where inquiry_id = $1`, `delete from project_inquiries where id = $1`} {
		if err == nil {
			_, err = tx.ExecContext(ctx, q, id)
		}
	}
	if err == nil {
		err = audit(ctx, tx, me(r).ID, "lead.erased", "lead", id, map[string]any{})
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RunFollowUpReminders emails whoever owns a lead once its follow-up date has passed.
func (s Service) RunFollowUpReminders(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.SendFollowUpReminders(ctx); err != nil {
			s.Log.Error("follow-up reminders failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// SendFollowUpReminders claims due leads before sending, so two API instances never both send one.
func (s Service) SendFollowUpReminders(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `update project_inquiries i set follow_up_reminded_for = follow_up_at
		where follow_up_at < now() and follow_up_reminded_for is distinct from follow_up_at
		and status::text in ('new','contacted','qualified','proposal')
		returning id, reference, coalesce((select u.email from auth.users u join profiles p on p.id = u.id where p.id = i.assigned_to and p.is_active), '')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type due struct{ id, ref, to string }
	var all []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.ref, &d.to); err != nil {
			return err
		}
		all = append(all, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range all {
		to := []string{d.to}
		if d.to == "" {
			to = settings.Recipients(ctx, s.DB, s.NotifyFallback)
		}
		for _, addr := range to {
			m := email.Message{To: addr, Subject: "Follow-up due: " + d.ref, Text: "The follow-up date for lead " + d.ref + " has passed.\n\n" + s.SiteURL + "/admin/leads/" + d.id + "\n"}
			if err := s.Sender.Send(ctx, m); err != nil {
				s.Log.Error("follow-up reminder not sent", "reference", d.ref, "err", err)
			}
		}
	}
	return nil
}
