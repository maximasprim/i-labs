// Package admin implements the staff-only API: leads, dashboard and content management.
// Every route here must be mounted behind auth.Middleware; handlers re-check roles where rules differ.
package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/assistant"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/consult"
	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/media"
	"github.com/primus-solutions/api/internal/portal"
)

type Service struct {
	DB      *sql.DB
	Log     *slog.Logger
	AI      *assistant.Client   // nil when the assistant is not connected
	Consult *consult.Service    // consultation bookings
	Files   *attachment.Service // inquiry attachments; nil when file storage is not configured
	Media   *media.Service      // the picture library; nil when file storage is not configured

	// RetentionDays is how long saved assistant conversations are kept; 0 means none are being saved.
	RetentionDays int

	// Sender and SiteURL are used to email client portal invitations. Without a Sender the invitation link is only shown to the staff member.
	Sender  email.Sender
	SiteURL string

	// Notifier emails clients and the project team when something new happens on a project. Optional.
	Notifier *portal.Notifier

	// NotifyFallback is the deployment's INQUIRY_NOTIFY_TO; it is shown in the notification settings and used while no list is saved.
	NotifyFallback string
}

var (
	leadRoles    = []string{"owner", "admin", "sales"}
	contentRoles = []string{"owner", "admin", "editor"}
	uuidRe       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	slugRe       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

func (s Service) Routes(r chi.Router) {
	r.Get("/me", s.me)
	r.Get("/dashboard", s.dashboard)
	s.academyRoutes(r) // has its own role groups: editors run courses

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(leadRoles...))
		r.Get("/staff", s.staff)
		r.Get("/leads", s.listLeads)
		r.Get("/reports", s.reports)
		r.Get("/consultations", s.listConsultations)
		r.Get("/conversations/summary", s.conversationsSummary)
		r.Get("/conversations", s.listConversations)
		r.Get("/conversations/{id}", s.getConversation)
		r.Patch("/consultations/{id}", s.updateConsultation)
		r.With(auth.RequireRole("owner", "admin")).Get("/leads/export.csv", s.exportLeads)
		r.Get("/leads/{id}", s.getLead)
		r.Patch("/leads/{id}", s.updateLead)
		r.With(auth.RequireRole("owner", "admin")).Delete("/leads/{id}", s.deleteLead)
		r.Put("/leads/{id}/priority", s.setPriority)
		r.Post("/leads/{id}/insights", s.leadInsights)
		r.Post("/leads/{id}/notes", s.addNote)
		r.Get("/uploads/{id}/download", s.downloadAttachment)
	})

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole("owner", "admin"))
		r.Post("/conversations/{id}/erase", s.eraseConversation)
		r.Post("/uploads/{id}/erase", s.eraseAttachment)
		r.Get("/team", s.listTeam)
		r.Post("/team", s.addMember)
		r.Patch("/team/{id}", s.updateMember)
		r.Get("/consultations/availability", s.getAvailability)
		r.Put("/consultations/availability", s.putAvailability)
		r.Get("/scoring", s.getScoringConfig)
		r.Put("/scoring", s.putScoringConfig)
		r.With(auth.RequireRole("owner")).Get("/payments", s.listPayments)
		r.With(auth.RequireRole("owner")).Post("/payments/{id}/refund", s.refundPayment)
		r.With(auth.RequireRole("owner", "admin")).Post("/uploads/{id}/text", s.attachmentText)
		r.Get("/reports/business", s.businessReport)
		r.Get("/settings/careers", s.getCareers)
		r.Put("/settings/careers", s.putCareers)
		r.Get("/settings/home", s.getHomeSettings)
		r.Put("/settings/home", s.putHomeSettings)
		r.Get("/settings/company", s.getCompanySettings)
		r.Put("/settings/company", s.putCompanySettings)
		r.Get("/settings/lead-options", s.getLeadOptionSettings)
		r.Put("/settings/lead-options", s.putLeadOptionSettings)
		r.Get("/settings/notifications", s.getNotificationSettings)
		r.Put("/settings/notifications", s.putNotificationSettings)
		r.Get("/assistant", s.assistantStatus)
		r.Post("/assistant/provider", s.switchProvider)
	})

	// Client portal administration: owners, admins and project managers (a separate group so the role list is its own).
	r.Group(s.portalRoutes)

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(contentRoles...))
		s.contentRoutes(r)
		s.mediaRoutes(r)
	})
}

func (s Service) me(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]string{"id": u.ID, "name": u.Name, "role": u.Role}})
}

// ---------- shared helpers ----------

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// audit records a sensitive action. Detail holds field names and ids, never personal text.
func audit(ctx context.Context, db execer, actor, action, entity, entityID string, detail any) error {
	b, _ := json.Marshal(detail)
	_, err := db.ExecContext(ctx, `insert into audit_logs (actor_id, action, entity, entity_id, detail) values ($1,$2,$3,$4,$5)`, actor, action, entity, entityID, b)
	return err
}

func (s Service) fail(w http.ResponseWriter, err error) {
	var he httpErr
	if errors.As(err, &he) {
		httpx.Error(w, he.status, he.code, he.msg, he.fields)
		return
	}
	s.Log.Error("admin error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
}

type httpErr struct {
	status int
	code   string
	msg    string
	fields map[string]string
}

func (e httpErr) Error() string { return e.code + ": " + e.msg }

func notFound() httpErr {
	return httpErr{status: http.StatusNotFound, code: "not_found", msg: "That item was not found."}
}
func invalid(msg string, fields map[string]string) httpErr {
	return httpErr{status: http.StatusUnprocessableEntity, code: "validation_failed", msg: msg, fields: fields}
}

func decode(r *http.Request, w http.ResponseWriter, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return httpErr{status: http.StatusBadRequest, code: "invalid_json", msg: "The request body could not be read."}
	}
	return nil
}

type qb struct {
	where []string
	args  []any
}

func (q *qb) add(cond string, v any) {
	q.args = append(q.args, v)
	q.where = append(q.where, strings.Replace(cond, "?", fmt.Sprintf("$%d", len(q.args)), 1))
}
func (q *qb) clause() string {
	if len(q.where) == 0 {
		return "true"
	}
	return strings.Join(q.where, " and ")
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

type pageMeta struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

func paging(r *http.Request) (page, size int) {
	fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
	fmt.Sscanf(r.URL.Query().Get("pageSize"), "%d", &size)
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// copyBody streams a stored file to the response. A failure part way can only be a closed connection, so it is not reported.
func copyBody(w http.ResponseWriter, body io.Reader) (int64, error) { return io.Copy(w, body) }
