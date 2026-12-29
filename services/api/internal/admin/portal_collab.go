package admin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/portal"
	"github.com/primus-solutions/api/internal/upload"
)

// Documents, the project discussion and change requests, from the staff side.

func (s Service) collabRoutes(r interface {
	Post(string, http.HandlerFunc)
	Patch(string, http.HandlerFunc)
	Delete(string, http.HandlerFunc)
	Get(string, http.HandlerFunc)
}) {
	r.Post("/portal/projects/{id}/documents", s.uploadDocument)
	r.Get("/portal/documents/{id}/download", s.downloadDocument)
	r.Patch("/portal/documents/{id}", s.patchDocument)
	r.Delete("/portal/documents/{id}", s.deleteDocument)
	r.Post("/portal/projects/{id}/messages", s.postStaffMessage)
	r.Patch("/portal/change-requests/{id}", s.decideChangeRequest)
}

func formBool(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "true" || v == "1" || v == "on"
}

func humanBytes(n int) string {
	if n >= 1<<20 {
		return strconv.FormatFloat(float64(n)/float64(1<<20), 'f', -1, 64) + " MB"
	}
	return strconv.Itoa(n/1024) + " KB"
}

// uploadDocument checks the file's CONTENT (never its name or the type the browser claims), stores it under a random key in private
// storage, and only then lets it be shared. The record is made hidden first, so a client can never see a document whose file is not
// stored, and a failed store leaves no record.
func (s Service) uploadDocument(w http.ResponseWriter, r *http.Request) {
	projectID, good := s.pid(w, r)
	if !good {
		return
	}
	if s.Files == nil {
		s.fail(w, filesOff())
		return
	}
	max := s.Files.Set.MaxBytes
	r.Body = http.MaxBytesReader(w, r.Body, int64(max)+(1<<20))
	if err := r.ParseMultipartForm(int64(max) + (1 << 20)); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.fail(w, httpErr{status: http.StatusRequestEntityTooLarge, code: "file_too_large", msg: "That file is too large. The limit is " + humanBytes(max) + "."})
			return
		}
		s.fail(w, httpErr{status: http.StatusBadRequest, code: "invalid_upload", msg: "The upload could not be read."})
		return
	}
	defer r.MultipartForm.RemoveAll() //nolint:errcheck
	fh := r.MultipartForm.File["file"]
	if len(fh) != 1 {
		s.fail(w, invalid("Choose one file to upload.", map[string]string{"file": "Choose one file to upload."}))
		return
	}
	f, err := fh[0].Open()
	if err != nil {
		s.fail(w, err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		s.fail(w, err)
		return
	}
	res, rej := upload.Inspect(fh[0].Filename, data, max)
	if rej != nil {
		status := http.StatusUnprocessableEntity
		if rej.Code == "too_large" {
			status = http.StatusRequestEntityTooLarge
		}
		s.fail(w, httpErr{status: status, code: rej.Code, msg: rej.Message, fields: map[string]string{"file": rej.Message}})
		return
	}
	val := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	title := val("title")
	if title == "" {
		title = strings.TrimSuffix(res.Name, "."+res.Ext)
	}
	key := attachment.NewKey(res.Ext)
	in := portal.DocumentInput{Title: title, Description: val("description"), RequiresApproval: formBool(val("requiresApproval")), Share: formBool(val("share"))}
	id, err := s.pstaff().AddDocument(r.Context(), s.actor(r), projectID, in, portal.File{Key: key, Name: res.Name, Kind: res.Kind, ContentType: res.ContentType, SHA256: res.SHA256, Size: res.Size})
	if err != nil {
		s.failP(w, err)
		return
	}
	if err := s.Files.Store.Put(r.Context(), key, data, res.ContentType); err != nil {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.DB.ExecContext(c, `delete from project_documents where id = $1`, id) // no record without its file
		s.Log.Error("document store failed", "err", err)
		s.fail(w, httpErr{status: http.StatusBadGateway, code: "storage_failed", msg: "The file could not be stored. Try again."})
		return
	}
	if in.Share {
		if _, _, err := s.pstaff().ShareDocument(r.Context(), s.actor(r), id); err != nil {
			s.failP(w, err)
			return
		}
		s.notifyShared(projectID, in.RequiresApproval)
	}
	d, _, err := s.pstaff().GetDocument(r.Context(), id)
	if err != nil {
		s.failP(w, err)
		return
	}
	created(w, d)
}

func (s Service) notifyShared(projectID string, requiresApproval bool) {
	if requiresApproval {
		s.Notifier.Clients(projectID, portal.EvDocumentAwait)
		return
	}
	s.Notifier.Clients(projectID, portal.EvDocument)
}

func (s Service) patchDocument(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.DocumentPatch
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	d, project, newly, err := s.pstaff().UpdateDocument(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	if newly {
		s.notifyShared(project, d.RequiresApproval)
	}
	ok(w, d)
}

func (s Service) deleteDocument(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	if err := s.pstaff().DeleteDocument(r.Context(), s.actor(r), id); err != nil {
		s.failP(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s Service) downloadDocument(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	if s.Files == nil {
		s.fail(w, filesOff())
		return
	}
	st, err := s.pstaff().StaffDocument(r.Context(), id)
	if err != nil {
		s.failP(w, err)
		return
	}
	f, err := s.Files.Store.Get(r.Context(), st.Key)
	if err != nil {
		s.fail(w, notFound())
		return
	}
	defer f.Close()
	portal.ServeStored(w, st, f)
}

func (s Service) postStaffMessage(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	m, err := s.pstaff().PostMessage(r.Context(), s.actor(r), me(r).Name, id, in.Body)
	if err != nil {
		s.failP(w, err)
		return
	}
	s.Notifier.Clients(id, portal.EvStaffMessage)
	created(w, m)
}

func (s Service) decideChangeRequest(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.ChangeDecision
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	c, project, err := s.pstaff().DecideChangeRequest(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	if c.Status == "accepted" || c.Status == "declined" {
		s.Notifier.Clients(project, portal.EvChangeDecided)
	}
	ok(w, c)
}
