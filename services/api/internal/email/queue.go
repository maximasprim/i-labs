package email

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"time"
)

const maxAttempts = 6 // after 10, 20, 40, 80, 160 and 320 minutes

// Queue keeps a failed email and tries it again later. Set DB before use; without it, it only passes messages on.
type Queue struct {
	Inner Sender
	DB    *sql.DB
	Log   *slog.Logger
}

// Send still reports the first failure, so callers record it as before.
func (q *Queue) Send(ctx context.Context, m Message) error {
	err := q.Inner.Send(ctx, m)
	// Sign-in and invitation links are secrets: they are never stored. Staff resend those by hand.
	if err == nil || q.DB == nil || strings.Contains(m.Text, "token=") {
		return err
	}
	raw, jerr := json.Marshal(m)
	if jerr == nil {
		_, jerr = q.DB.ExecContext(context.WithoutCancel(ctx), `insert into email_outbox (message) values ($1)`, string(raw))
	}
	if jerr != nil {
		q.Log.Error("failed email could not be queued", "err", jerr)
	}
	return err
}

// Retry sends what is due. The update claims rows, so two API instances do not both send one.
func (q *Queue) Retry(ctx context.Context) error {
	rows, err := q.DB.QueryContext(ctx, `update email_outbox set attempts = attempts + 1, next_at = now() + interval '5 minutes' * power(2, attempts + 1)
		where id in (select id from email_outbox where next_at <= now() order by next_at limit 20 for update skip locked)
		returning id, message, attempts`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type due struct {
		id       string
		raw      []byte
		attempts int
	}
	var all []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.raw, &d.attempts); err != nil {
			return err
		}
		all = append(all, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range all {
		var m Message
		sendErr := json.Unmarshal(d.raw, &m)
		if sendErr == nil {
			sendErr = q.Inner.Send(ctx, m)
		}
		if sendErr != nil && d.attempts < maxAttempts {
			continue
		}
		if sendErr != nil {
			q.Log.Error("email given up after retries", "subject", m.Subject, "err", sendErr)
		}
		if _, err := q.DB.ExecContext(ctx, `delete from email_outbox where id = $1`, d.id); err != nil {
			return err
		}
	}
	return nil
}

// Run retries until ctx ends.
func (q *Queue) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := q.Retry(ctx); err != nil {
				q.Log.Error("email retry failed", "err", err)
			}
		}
	}
}
