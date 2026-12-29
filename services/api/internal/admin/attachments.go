package admin

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/httpx"
)

func filesOff() httpErr {
	return httpErr{status: http.StatusServiceUnavailable, code: "storage_unavailable", msg: "File storage is not configured on this server."}
}

// downloadAttachment sends one file to a signed-in staff member who handles leads. Every download is audited on the lead's
// activity list, and the audit entry is written before any byte is sent: if it cannot be recorded, nothing is sent.
// Files are always sent as downloads (never shown inside the site), with a policy that would stop anything in them running.
func (s Service) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	if s.Files == nil {
		s.fail(w, filesOff())
		return
	}
	f, err := s.Files.Open(r.Context(), id)
	if errors.Is(err, attachment.ErrNotFound) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	defer f.Body.Close()
	if err := audit(r.Context(), s.DB, me(r).ID, "attachment.downloaded", "lead", f.InquiryID, map[string]string{"attachment": f.ID, "kind": f.Kind}); err != nil {
		s.fail(w, err)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	h := w.Header()
	h.Set("Content-Type", f.ContentType)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	h.Set("Content-Length", strconv.Itoa(f.Size))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = copyBody(w, f.Body)
}

// eraseAttachment permanently deletes one attached file: its record, and the file itself. Owners and admins only.
func (s Service) eraseAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	if s.Files == nil {
		s.fail(w, filesOff())
		return
	}
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	var inquiryID, kind string
	var size int
	err = tx.QueryRowContext(r.Context(), `select inquiry_id, kind, size_bytes from inquiry_attachments where id = $1 and inquiry_id is not null for update`, id).Scan(&inquiryID, &kind, &size)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	// Deleting the record queues the stored file for removal (a database trigger), so the file cannot be forgotten.
	if _, err := tx.ExecContext(r.Context(), `delete from inquiry_attachments where id = $1`, id); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), tx, me(r).ID, "attachment.erased", "lead", inquiryID, map[string]any{"attachment": id, "kind": kind, "bytes": size}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	// Remove the file now. If storage is down this fails quietly and the periodic purge retries until it is gone.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := s.Files.DrainOrphans(ctx); err != nil {
		s.Log.Error("removing an erased file from storage failed; it will be retried", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]bool{"erased": true}})
}
