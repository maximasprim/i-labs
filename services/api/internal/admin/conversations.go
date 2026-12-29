package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

// Saved assistant conversations. Only exist when ASSISTANT_RETENTION_DAYS is set. Staff who handle leads can read
// them (every view is audited); only owners and admins can erase one.

type conversationRow struct {
	ID            string    `json:"id"`
	StartedAt     time.Time `json:"startedAt"`
	LastMessageAt time.Time `json:"lastMessageAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
	MessageCount  int       `json:"messageCount"`
	Escalated     bool      `json:"escalated"`
	Preview       string    `json:"preview"`
}

type conversationMessage struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Mode      string    `json:"mode,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s Service) conversationsSummary(w http.ResponseWriter, r *http.Request) {
	var total int
	if err := s.DB.QueryRowContext(r.Context(), `select count(*) from assistant_conversations where expires_at > now()`).Scan(&total); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"retentionDays": s.RetentionDays, "saving": s.RetentionDays > 0, "total": total}})
}

func (s Service) listConversations(w http.ResponseWriter, r *http.Request) {
	q := &qb{}
	q.where = append(q.where, "c.expires_at > now()") // expired conversations are hidden even before the purge removes them
	switch r.URL.Query().Get("escalated") {
	case "":
	case "true":
		q.where = append(q.where, "c.escalated")
	default:
		s.fail(w, invalid("Unknown filter.", map[string]string{"escalated": "Use true or leave empty."}))
		return
	}
	if term := strings.TrimSpace(r.URL.Query().Get("q")); term != "" {
		if len([]rune(term)) > 100 {
			s.fail(w, invalid("Search is too long.", map[string]string{"q": "Use 100 characters or fewer."}))
			return
		}
		q.add(`exists (select 1 from assistant_messages m where m.conversation_id = c.id and m.content ilike ? escape '\')`, "%"+likeEscape(term)+"%")
	}
	page, size := paging(r)
	var total int
	if err := s.DB.QueryRowContext(r.Context(), `select count(*) from assistant_conversations c where `+q.clause(), q.args...).Scan(&total); err != nil {
		s.fail(w, err)
		return
	}
	args := append(append([]any{}, q.args...), size, (page-1)*size)
	rows, err := s.DB.QueryContext(r.Context(), `
		select c.id, c.started_at, c.last_message_at, c.expires_at, c.message_count, c.escalated,
		       coalesce((select left(m.content, 160) from assistant_messages m where m.conversation_id = c.id and m.role = 'visitor' order by m.id limit 1), '')
		  from assistant_conversations c where `+q.clause()+`
		 order by c.last_message_at desc, c.id
		 limit $`+strconv.Itoa(len(q.args)+1)+` offset $`+strconv.Itoa(len(q.args)+2), args...)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	out := []conversationRow{}
	for rows.Next() {
		var c conversationRow
		if err := rows.Scan(&c.ID, &c.StartedAt, &c.LastMessageAt, &c.ExpiresAt, &c.MessageCount, &c.Escalated, &c.Preview); err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out, Meta: pageMeta{page, size, total}})
}

func (s Service) getConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var c conversationRow
	err := s.DB.QueryRowContext(r.Context(), `select id, started_at, last_message_at, expires_at, message_count, escalated from assistant_conversations where id = $1 and expires_at > now()`, id).
		Scan(&c.ID, &c.StartedAt, &c.LastMessageAt, &c.ExpiresAt, &c.MessageCount, &c.Escalated)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), `select role, content, coalesce(mode, ''), created_at from assistant_messages where conversation_id = $1 order by id`, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	msgs := []conversationMessage{}
	for rows.Next() {
		var m conversationMessage
		if err := rows.Scan(&m.Role, &m.Content, &m.Mode, &m.CreatedAt); err != nil {
			s.fail(w, err)
			return
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		s.fail(w, err)
		return
	}
	// Reading a visitor's words is itself recorded. If the record cannot be written, nothing is shown.
	if err := audit(r.Context(), s.DB, me(r).ID, "assistant.conversation_viewed", "assistant_conversation", id, map[string]int{"messages": len(msgs)}); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"conversation": c, "messages": msgs}})
}

// eraseConversation permanently deletes one saved conversation and its messages (for example, when a visitor asks).
func (s Service) eraseConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(r.Context(), `select message_count from assistant_conversations where id = $1`, id).Scan(&n); errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `delete from assistant_conversations where id = $1`, id); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), tx, me(r).ID, "assistant.conversation_erased", "assistant_conversation", id, map[string]int{"messages": n}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]bool{"erased": true}})
}
