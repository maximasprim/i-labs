package portal

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

// The client side of documents, the discussion and change requests. Everything goes through the membership rule, and anything
// that is not the caller's is "not found".

// ServeStored streams a stored file as a download. It sets the headers that stop a browser from running or sniffing it, and
// never a link to storage: the file only ever leaves through this function, after the caller has been authorised.
func ServeStored(w http.ResponseWriter, st Stored, body io.Reader) {
	w.Header().Set("Content-Type", st.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": st.FileName}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if st.Size > 0 {
		w.Header().Set("Content-Length", strconv.Itoa(st.Size))
	}
	_, _ = io.Copy(w, body)
}

func (s Service) download(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	if s.Store == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "files_unavailable", "File downloads are not available right now.", nil)
		return
	}
	st, err := s.DocumentFile(r.Context(), c.ID, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	f, err := s.Store.Get(r.Context(), st.Key)
	if err != nil {
		s.Log.Error("document file missing", "err", err)
		httpx.Error(w, http.StatusNotFound, "not_found", "That item was not found.", nil)
		return
	}
	defer f.Close()
	ServeStored(w, st, f)
}

func (s Service) approveDocument(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	var in struct {
		Comment string `json:"comment"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := decodeJSON(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	d, project, err := s.ApproveDocument(r.Context(), c.ID, chi.URLParam(r, "id"), in.Comment)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Notify.Staff(project, EvClientDocument)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: d})
}

func (s Service) postMessage(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	var in struct {
		Body string `json:"body"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decodeJSON(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	id := chi.URLParam(r, "id")
	m, err := s.PostMessage(r.Context(), c.ID, id, in.Body)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Notify.Staff(id, EvClientMessage)
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: m})
}

func (s Service) submitChangeRequest(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	var in struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decodeJSON(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	id := chi.URLParam(r, "id")
	cr, err := s.SubmitChangeRequest(r.Context(), c.ID, id, in.Title, in.Description)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Notify.Staff(id, EvChangeSubmitted)
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: cr})
}

func (s Service) withdrawChangeRequest(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	cr, project, err := s.WithdrawChangeRequest(r.Context(), c.ID, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Notify.Staff(project, EvChangeWithdrawn)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: cr})
}
