package inquiry

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/primus-solutions/api/internal/httpx"
)

type Input struct {
	FullName      string `json:"fullName"`
	Email         string `json:"email"`
	Organization  string `json:"organization"`
	Country       string `json:"country"`
	ServiceSlug   string `json:"serviceSlug"`
	Description   string `json:"description"`
	BudgetRange   string `json:"budgetRange"`
	Timeline      string `json:"timeline"`
	ContactMethod string `json:"contactMethod"`
	Consent       bool   `json:"consent"`
	Website       string `json:"website"` // honeypot: must stay empty
	// Files uploaded beforehand through /api/v1/uploads. They are attached to the inquiry in the same transaction that saves it.
	AttachmentIDs []string `json:"attachmentIds"`
}

// maxAttachmentIDs is the hard ceiling on how many ids a request may list. The real limit is the operator's setting
// (Handler.MaxAttachments), which can only be lower.
const maxAttachmentIDs = 10

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Record struct {
	Source    string    `json:"source"` // defaults to "website"
	Reference string    `json:"reference"`
	Input     Input     `json:"-"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store persists inquiries. The Postgres implementation is added when DATABASE_URL is set.
type Store interface {
	Save(Record) error
}

// MemoryStore is for local development only.
type MemoryStore struct {
	mu   sync.Mutex
	rows []Record
}

func (m *MemoryStore) Save(r Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, r)
	return nil
}

func (m *MemoryStore) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rows)
}

// Validate returns field errors keyed by JSON field name.
func Validate(in Input) map[string]string {
	errs := map[string]string{}
	if n := len(strings.TrimSpace(in.FullName)); n < 2 || n > 120 {
		errs["fullName"] = "Enter your full name."
	}
	if _, err := mail.ParseAddress(in.Email); err != nil || len(in.Email) > 200 {
		errs["email"] = "Enter a valid email address."
	}
	if n := len(strings.TrimSpace(in.Description)); n < 20 || n > 4000 {
		errs["description"] = "Describe the project in 20 to 4000 characters."
	}
	if len(in.Organization) > 160 {
		errs["organization"] = "Keep this under 160 characters."
	}
	if !in.Consent {
		errs["consent"] = "Please agree to the privacy notice so we can respond."
	}
	if msg := validateAttachmentIDs(in.AttachmentIDs); msg != "" {
		errs["attachmentIds"] = msg
	}
	return errs
}

// validateAttachmentIDs checks only the shape of the list. Whether each file exists, is unexpired and is unclaimed is
// decided by the database in the same transaction that saves the inquiry.
func validateAttachmentIDs(ids []string) string {
	if len(ids) > maxAttachmentIDs {
		return "Too many attachments."
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !uuidRe.MatchString(id) {
			return "One of the attachments is not valid. Please attach it again."
		}
		if seen[id] {
			return "The same file was attached twice."
		}
		seen[id] = true
	}
	return ""
}

// ErrAttachments is returned by a Store when a listed attachment is unknown, expired or already used.
var ErrAttachments = errors.New("attachments not available")

func NewReference() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("PM-%s-%X", time.Now().UTC().Format("060102"), b)
}

type Handler struct {
	Store    Store
	Log      *slog.Logger
	Notifier Notifier // optional
	// MaxAttachments is how many files one inquiry may carry. Zero (the default) means attachments are switched off.
	MaxAttachments int
}

func (h Handler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var in Input
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	// Honeypot: pretend success so bots learn nothing, store nothing.
	if in.Website != "" {
		httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: map[string]string{"reference": NewReference()}})
		return
	}
	if errs := Validate(in); len(errs) > 0 {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", errs)
		return
	}
	if n := len(in.AttachmentIDs); n > h.MaxAttachments {
		msg := "Please send your inquiry without attachments, or try again later."
		if h.MaxAttachments > 0 {
			msg = "You can attach up to " + strconv.Itoa(h.MaxAttachments) + " files."
		}
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", map[string]string{"attachmentIds": msg})
		return
	}
	rec := Record{Reference: NewReference(), Input: in, Status: "new", CreatedAt: time.Now().UTC()}
	if err := h.Store.Save(rec); errors.Is(err, ErrAttachments) {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.",
			map[string]string{"attachmentIds": "One of your attachments expired or could not be used. Please attach it again."})
		return
	} else if err != nil {
		h.Log.Error("inquiry save failed", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "save_failed", "We could not save your inquiry. Please try again.", nil)
		return
	}
	// Log the reference only, never contact details or message text.
	h.Log.Info("inquiry received", "reference", rec.Reference)
	if h.Notifier != nil {
		go h.Notifier.Notify(rec) // never block or fail the response on email
	}
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: map[string]string{"reference": rec.Reference}})
}
