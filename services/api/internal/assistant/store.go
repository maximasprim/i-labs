package assistant

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"
)

// maxStoredMessages stops one session from growing without limit.
const maxStoredMessages = 200

// Exchange is one visitor message and the assistant's answer to it.
type Exchange struct {
	SessionID string
	Visitor   string
	Reply     string
	Mode      string
	Escalate  bool
}

// Recorder saves exchanges for staff review. It is optional: with no recorder nothing is kept.
type Recorder interface {
	Record(ctx context.Context, e Exchange) error
}

// Store keeps conversations in Postgres, only for RetentionDays, with contact details removed.
type Store struct {
	DB            *sql.DB
	RetentionDays int
}

func trimTo(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

// Record saves one exchange. Emails, links and phone numbers are removed from both sides before anything is written.
// With retention off, or an id the AI service did not issue, it does nothing.
func (s Store) Record(ctx context.Context, e Exchange) error {
	if s.RetentionDays <= 0 || !sessionRe.MatchString(e.SessionID) {
		return nil
	}
	visitor := trimTo(ScrubContact(e.Visitor), 3000)
	reply := trimTo(ScrubContact(e.Reply), 3000)
	if visitor == "" || reply == "" {
		return nil
	}
	mode := e.Mode
	if !validMode[mode] {
		mode = "fallback"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `
		insert into assistant_conversations (session_id, expires_at, message_count, escalated)
		values ($1, now() + make_interval(days => $2), 2, $3)
		on conflict (session_id) do update
		   set last_message_at = now(),
		       expires_at = now() + make_interval(days => $2),
		       message_count = assistant_conversations.message_count + 2,
		       escalated = assistant_conversations.escalated or excluded.escalated
		 where assistant_conversations.message_count < $4
		returning id`, e.SessionID, s.RetentionDays, e.Escalate, maxStoredMessages).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // conversation is at its size limit
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `insert into assistant_messages (conversation_id, role, content, mode) values ($1,'visitor',$2,null), ($1,'assistant',$3,$4)`, id, visitor, reply, mode); err != nil {
		return err
	}
	return tx.Commit()
}

// Purge deletes expired conversations. If retention was shortened since they were saved, their expiry is brought
// forward first, so a shorter setting takes effect on existing records too. It returns how many were deleted.
func (s Store) Purge(ctx context.Context) (int64, error) {
	if s.RetentionDays > 0 {
		if _, err := s.DB.ExecContext(ctx, `update assistant_conversations set expires_at = last_message_at + make_interval(days => $1)
			where expires_at > last_message_at + make_interval(days => $1)`, s.RetentionDays); err != nil {
			return 0, err
		}
	}
	res, err := s.DB.ExecContext(ctx, `delete from assistant_conversations where expires_at <= now()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// RunPurge deletes expired conversations now and then on a schedule, until ctx ends. It runs even when saving is
// switched off, so conversations saved earlier still disappear when their time is up. Logs record only a count.
func (s Store) RunPurge(ctx context.Context, every time.Duration, log *slog.Logger) {
	run := func() {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		n, err := s.Purge(c)
		switch {
		case err != nil:
			log.Error("purging saved assistant conversations failed", "err", err)
		case n > 0:
			log.Info("expired assistant conversations deleted", "count", n)
		}
	}
	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
