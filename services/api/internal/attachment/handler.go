package attachment

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/upload"
)

// Handler serves the public upload endpoints. Svc is nil when attachments are switched off.
type Handler struct {
	Svc *Service
	Log *slog.Logger
}

var extensions = map[string]string{"pdf": ".pdf", "png": ".png", "jpeg": ".jpg,.jpeg", "txt": ".txt", "docx": ".docx", "xlsx": ".xlsx"}

// Config tells the website whether to show the file picker and what to promise visitors.
func (h Handler) Config(w http.ResponseWriter, _ *http.Request) {
	if h.Svc == nil {
		httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": false}})
		return
	}
	var accept []string
	for _, k := range upload.AllowedKinds() {
		accept = append(accept, extensions[k])
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{
		"enabled": true, "maxBytes": h.Svc.Set.MaxBytes, "maxFiles": h.Svc.Set.MaxFiles,
		"accept": accept, "pendingHours": int(h.Svc.Set.PendingTTL / time.Hour),
	}})
}

// Upload accepts exactly one file, checks it by its content, stores it privately and records it as waiting for an inquiry.
// Nothing about the file is trusted: not its name, not the type the browser claims, not its size header.
func (h Handler) Upload(w http.ResponseWriter, r *http.Request) {
	s := h.Svc
	if s == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "uploads_disabled", "File attachments are not available right now. You can still send your inquiry without one.", nil)
		return
	}
	// The server's usual read deadline is short; a slow phone connection needs longer to send a few megabytes.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(40 * time.Second))
	r.Body = http.MaxBytesReader(w, r.Body, int64(s.Set.MaxBytes)+(64<<10))

	mr, err := r.MultipartReader()
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_upload", "The file could not be read. Please try again.", nil)
		return
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_upload", "The file could not be read. Please try again.", nil)
		return
	}
	data, err := io.ReadAll(io.LimitReader(part, int64(s.Set.MaxBytes)+1))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) || len(data) > s.Set.MaxBytes {
		h.tooLarge(w)
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_upload", "The file could not be read. Please try again.", nil)
		return
	}
	// One file per request keeps limits and error messages simple. Anything more is refused rather than quietly ignored.
	if next, err := mr.NextPart(); err == nil {
		_ = next.Close()
		httpx.Error(w, http.StatusBadRequest, "invalid_upload", "Please send one file at a time.", nil)
		return
	}

	res, rej := upload.Inspect(part.FileName(), data, s.Set.MaxBytes)
	if rej != nil {
		if rej.Code == "too_large" {
			h.tooLarge(w)
			return
		}
		httpx.Error(w, http.StatusUnprocessableEntity, "file_rejected", rej.Message, map[string]string{"file": rej.Message})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	// A cap on everything waiting at once, so nobody can fill the disk with files that never become inquiries.
	var pending int
	if err := s.DB.QueryRowContext(ctx, `select count(*) from inquiry_attachments where inquiry_id is null and expires_at > now()`).Scan(&pending); err != nil {
		s.fail(w, "count", err)
		return
	}
	if pending >= s.Set.MaxPending {
		httpx.Error(w, http.StatusServiceUnavailable, "uploads_busy", "We are receiving a lot of files right now. Please try again in a few minutes, or send your inquiry without the file.", nil)
		return
	}

	// The record first, then the file: if we stop in between, the record simply expires, and no file is ever left unrecorded.
	key := NewKey(res.Ext)
	var id string
	err = s.DB.QueryRowContext(ctx, `insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, expires_at)
		values ($1,$2,$3,$4,$5,$6, now() + make_interval(secs => $7)) returning id`,
		key, res.Name, res.Kind, res.ContentType, res.Size, res.SHA256, s.Set.PendingTTL.Seconds()).Scan(&id)
	if err != nil {
		s.fail(w, "record", err)
		return
	}
	if err := s.Store.Put(ctx, key, data, res.ContentType); err != nil {
		cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ccancel()
		_, _ = s.DB.ExecContext(cctx, `delete from inquiry_attachments where id = $1`, id)
		s.fail(w, "store", err)
		return
	}
	// Log the id, type and size only. Never the file name, its contents or anything about the visitor.
	s.Log.Info("attachment uploaded", "id", id, "kind", res.Kind, "bytes", res.Size)
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: map[string]any{"id": id, "name": res.Name, "kind": res.Kind, "size": res.Size}})
}

func (h Handler) tooLarge(w http.ResponseWriter) {
	msg := "That file is larger than " + humanMB(h.Svc.Set.MaxBytes) + "."
	httpx.Error(w, http.StatusRequestEntityTooLarge, "file_too_large", msg, map[string]string{"file": msg})
}

func (s *Service) fail(w http.ResponseWriter, step string, err error) {
	s.Log.Error("attachment upload failed", "step", step, "err", err)
	httpx.Error(w, http.StatusInternalServerError, "upload_failed", "We could not save that file. Please try again, or send your inquiry without it.", nil)
}

func humanMB(n int) string {
	mb := n >> 20
	if mb < 1 {
		mb = 1
	}
	return strconv.Itoa(mb) + " MB"
}
