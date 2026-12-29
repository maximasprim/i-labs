package admin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/media"
	"github.com/primus-solutions/api/internal/upload"
)

func (s Service) mediaRoutes(r chi.Router) {
	r.Get("/media", s.listMedia)
	r.Post("/media", s.createMedia)
	r.Patch("/media/{id}", s.updateMedia)
	r.Post("/media/{id}/erase", s.eraseMedia)
}

func mediaOff() httpErr {
	return httpErr{status: http.StatusServiceUnavailable, code: "storage_unavailable", msg: "File storage is not configured on this server, so pictures cannot be added."}
}

func validAlt(alt string) string {
	n := utf8.RuneCountInString(alt)
	if n < 3 || n > 200 {
		return "Describe the picture in 3 to 200 characters, for people who cannot see it."
	}
	return ""
}

func (s Service) listMedia(w http.ResponseWriter, r *http.Request) {
	if s.Media == nil {
		s.fail(w, mediaOff())
		return
	}
	page, size := paging(r)
	items, total, err := s.Media.List(r.Context(), r.URL.Query().Get("q"), size, (page-1)*size)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: items, Meta: pageMeta{page, size, total}})
}

// createMedia adds one picture. Form fields: `alt` (required description) and `file`.
func (s Service) createMedia(w http.ResponseWriter, r *http.Request) {
	if s.Media == nil {
		s.fail(w, mediaOff())
		return
	}
	max := int64(s.Media.MaxBytes)
	r.Body = http.MaxBytesReader(w, r.Body, max+(1<<20))
	if err := r.ParseMultipartForm(max + (1 << 20)); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			s.fail(w, tooLarge(s.Media.MaxBytes))
			return
		}
		s.fail(w, httpErr{status: http.StatusBadRequest, code: "invalid_upload", msg: "The picture could not be read. Please try again."})
		return
	}
	defer r.MultipartForm.RemoveAll() //nolint:errcheck
	alt := strings.TrimSpace(r.FormValue("alt"))
	fields := map[string]string{}
	if msg := validAlt(alt); msg != "" {
		fields["alt"] = msg
	}
	var fh = r.MultipartForm.File["file"]
	if len(fh) != 1 {
		fields["file"] = "Choose one picture."
	}
	if len(fields) > 0 {
		s.fail(w, invalid("Some fields need attention.", fields))
		return
	}
	f, err := fh[0].Open()
	if err != nil {
		s.fail(w, httpErr{status: http.StatusBadRequest, code: "invalid_upload", msg: "The picture could not be read. Please try again."})
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(data)) > max {
		s.fail(w, tooLarge(s.Media.MaxBytes))
		return
	}
	u := me(r)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	item, err := s.Media.Create(ctx, fh[0].Filename, alt, data, u.ID)
	var rej *upload.Rejection
	switch {
	case errors.As(err, &rej):
		// The size in bytes was checked above, so a "too large" from the inspection means too many pixels: say that, not "4 MB".
		s.fail(w, invalid(rej.Message, map[string]string{"file": rej.Message}))
		return
	case errors.Is(err, media.ErrNotImage):
		s.fail(w, invalid(err.Error(), map[string]string{"file": "Only PNG and JPEG pictures can be added."}))
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), s.DB, u.ID, "media.uploaded", "media", item.ID, map[string]any{"kind": item.Kind, "bytes": item.Size}); err != nil {
		s.Log.Error("audit failed after a picture was added", "err", err)
	}
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: item})
}

func tooLarge(max int) httpErr {
	msg := fmt.Sprintf("That picture is larger than %d MB.", max>>20)
	return httpErr{status: http.StatusRequestEntityTooLarge, code: "file_too_large", msg: msg, fields: map[string]string{"file": msg}}
}

// updateMedia changes a picture's description. The picture itself never changes: to replace it, add a new one.
func (s Service) updateMedia(w http.ResponseWriter, r *http.Request) {
	if s.Media == nil {
		s.fail(w, mediaOff())
		return
	}
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var in struct {
		Alt string `json:"alt"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	alt := strings.TrimSpace(in.Alt)
	if msg := validAlt(alt); msg != "" {
		s.fail(w, invalid("Some fields need attention.", map[string]string{"alt": msg}))
		return
	}
	res, err := s.DB.ExecContext(r.Context(), `update media set alt_text = $1 where id = $2`, alt, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		s.fail(w, notFound())
		return
	}
	if err := audit(r.Context(), s.DB, me(r).ID, "media.updated", "media", id, map[string]any{"fields": []string{"alt"}}); err != nil {
		s.Log.Error("audit failed after a picture was changed", "err", err)
	}
	item, err := s.Media.Get(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: item})
}

// eraseMedia deletes a picture and its stored file, unless a page still shows it.
func (s Service) eraseMedia(w http.ResponseWriter, r *http.Request) {
	if s.Media == nil || s.Files == nil {
		s.fail(w, mediaOff())
		return
	}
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
	defer tx.Rollback() //nolint:errcheck
	var kind string
	var size int
	err = tx.QueryRowContext(r.Context(), `select kind, size_bytes from media where id = $1 for update`, id).Scan(&kind, &size)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	uses, err := media.UsedBy(r.Context(), tx, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(uses) > 0 {
		s.fail(w, httpErr{status: http.StatusConflict, code: "media_in_use", msg: inUseMessage(uses)})
		return
	}
	if _, err := tx.ExecContext(r.Context(), `delete from media where id = $1`, id); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), tx, me(r).ID, "media.erased", "media", id, map[string]any{"kind": kind, "bytes": size}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := s.Files.DrainOrphans(ctx); err != nil {
		s.Log.Error("removing an erased picture from storage failed; it will be retried", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]bool{"erased": true}})
}

func inUseMessage(uses []media.Use) string {
	names := []string{}
	for i, u := range uses {
		if i == 5 {
			names = append(names, fmt.Sprintf("and %d more", len(uses)-5))
			break
		}
		names = append(names, u.Kind+" \""+u.Title+"\"")
	}
	return "This picture is still used by " + strings.Join(names, ", ") + ". Remove it there first, then erase it."
}
