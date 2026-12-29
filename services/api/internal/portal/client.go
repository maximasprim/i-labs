package portal

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/storage"
)

// Membership is one organization a client actively belongs to.
type Membership struct {
	OrgID string `json:"organizationId"`
	Name  string `json:"organizationName"`
	Role  string `json:"role"`
}

// Client is the signed-in person on a portal request.
type Client struct {
	ID          string
	Name        string
	Memberships []Membership
}

type clientKey struct{}

func ClientFrom(ctx context.Context) (Client, bool) {
	c, ok := ctx.Value(clientKey{}).(Client)
	return c, ok
}

// Authenticator signs a portal request in. It trusts only a verified token, then asks the database who that person is.
type Authenticator struct {
	Verifier *auth.Verifier
	DB       *sql.DB
	Log      *slog.Logger
}

func (a Authenticator) subject(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !a.Verifier.Enabled() {
		httpx.Error(w, http.StatusServiceUnavailable, "auth_not_configured", "Sign-in is not configured.", nil)
		return "", false
	}
	tok := auth.BearerToken(r)
	if tok == "" {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.", nil)
		return "", false
	}
	sub, err := a.Verifier.Verify(r.Context(), tok)
	if err != nil {
		a.Log.Warn("portal token rejected", "reason", err.Error()) // never logs the token itself
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Your session is not valid. Sign in again.", nil)
		return "", false
	}
	return sub, true
}

// Account accepts any signed-in account. It is only for accepting an invitation, which is how an account first joins.
func (a Authenticator) Account(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub, ok := a.subject(w, r)
		if !ok {
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, Client{ID: sub})))
	})
}

// Member requires an active account that belongs to at least one active organization.
func (a Authenticator) Member(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub, ok := a.subject(w, r)
		if !ok {
			return
		}
		c, err := loadClient(r.Context(), a.DB, sub)
		if err != nil {
			a.Log.Error("portal membership lookup failed", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		if len(c.Memberships) == 0 {
			httpx.Error(w, http.StatusForbidden, "no_organization", "Your account is not linked to a client organization.", nil)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, c)))
	})
}

func loadClient(ctx context.Context, db *sql.DB, id string) (Client, error) {
	c := Client{ID: id, Memberships: []Membership{}}
	rows, err := db.QueryContext(ctx, `select a.full_name, m.org_id, o.name, m.role::text
		from organization_members m join client_accounts a on a.id = m.user_id join organizations o on o.id = m.org_id
		where m.user_id = $1 and m.is_active and a.is_active and o.status = 'active' order by o.name, o.id`, id)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Membership
		if err := rows.Scan(&c.Name, &m.OrgID, &m.Name, &m.Role); err != nil {
			return c, err
		}
		c.Memberships = append(c.Memberships, m)
	}
	return c, rows.Err()
}

// Service is the client side of the portal.
type Service struct {
	DB     *sql.DB
	Log    *slog.Logger
	Store  storage.Store // private file storage; nil when file storage is not configured
	Notify *Notifier     // optional
	// Pay starts a payment for an invoice this package has already authorised. Nil when payments are not wired.
	Pay func(w http.ResponseWriter, r *http.Request, invoiceID, email string)
}

// Routes mounts the client endpoints. Mount behind Authenticator.Member, except Accept, which uses Authenticator.Account.
func (s Service) Routes(a Authenticator, limit func(http.Handler) http.Handler) func(r chi.Router) {
	return func(r chi.Router) {
		r.With(limit).Post("/invitations/preview", s.preview)
		r.With(limit, a.Account).Post("/invitations/accept", s.accept)
		r.With(a.Account).Get("/learning", s.learning)
		r.With(a.Account).Post("/learning/lessons/{id}/complete", s.completeLesson)
		r.Group(func(r chi.Router) {
			r.Use(a.Member)
			r.Get("/me", s.me)
			r.Get("/projects", s.projects)
			r.Get("/projects/{id}", s.project)
			r.Get("/projects/{id}/invoices", s.invoices)
			r.With(limit).Post("/invoices/{id}/pay", s.payInvoice)
			r.Post("/milestones/{id}/approve", s.approve)
			r.Get("/documents/{id}/download", s.download)
			r.Post("/documents/{id}/approve", s.approveDocument)
			r.Post("/projects/{id}/messages", s.postMessage)
			r.Post("/projects/{id}/change-requests", s.submitChangeRequest)
			r.Post("/change-requests/{id}/withdraw", s.withdrawChangeRequest)
		})
	}
}

func (s Service) fail(w http.ResponseWriter, err error) {
	if p, ok := AsProblem(err); ok {
		httpx.Error(w, p.Status, p.Code, p.Msg, p.Fields)
		return
	}
	s.Log.Error("portal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
}

func (s Service) me(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"id": c.ID, "name": c.Name, "organizations": c.Memberships}})
}

// ProjectsFor lists the projects of every organization the user actively belongs to, and nothing else.
func (s Service) ProjectsFor(ctx context.Context, userID string) ([]Project, error) {
	rows, err := s.DB.QueryContext(ctx, `select `+projectCols+` from client_projects p join organizations o on o.id = p.org_id left join profiles mg on mg.id = p.manager_id
		where `+memberOf+` order by case p.status when 'active' then 0 when 'planning' then 1 when 'on_hold' then 2 else 3 end, p.created_at desc, p.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		p.ManagerID = nil // staff identifiers are never shown to clients
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s Service) projects(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	out, err := s.ProjectsFor(r.Context(), c.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

// ProjectFor returns one project in the client view: milestones, and only updates that are published and due. A project that
// is not in one of the user's organizations is "not found", the same as one that does not exist.
func (s Service) ProjectFor(ctx context.Context, userID, id string) (ProjectDetail, error) {
	var d ProjectDetail
	if !uuidOK(id) {
		return d, notFound()
	}
	p, err := scanProject(s.DB.QueryRowContext(ctx, `select `+projectCols+` from client_projects p join organizations o on o.id = p.org_id left join profiles mg on mg.id = p.manager_id
		where p.id = $2 and `+memberOf, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, notFound()
	}
	if err != nil {
		return d, err
	}
	p.ManagerID = nil
	d.Project = p
	var role string
	if err := s.DB.QueryRowContext(ctx, `select role::text from organization_members where org_id = $1 and user_id = $2 and is_active`, p.OrgID, userID).Scan(&role); err != nil {
		return d, err
	}
	d.YourRole = &role
	approver := role == "approver"
	if d.Milestones, err = milestones(ctx, s.DB, id, &approver); err != nil {
		return d, err
	}
	rows, err := s.DB.QueryContext(ctx, `select id, title, body, published_at, created_at from project_updates
		where project_id = $1 and published_at is not null and published_at <= now() order by published_at desc, id limit 100`, id)
	if err != nil {
		return d, err
	}
	d.Updates = []Update{}
	for rows.Next() {
		var u Update
		var pub sql.NullTime
		if err := rows.Scan(&u.ID, &u.Title, &u.Body, &pub, &u.CreatedAt); err != nil {
			rows.Close()
			return d, err
		}
		u.PublishedAt = &pub.Time
		d.Updates = append(d.Updates, u)
	}
	rows.Close()
	if d.Documents, err = documents(ctx, s.DB, id, true, approver); err != nil {
		return d, err
	}
	if d.Messages, err = messages(ctx, s.DB, id); err != nil {
		return d, err
	}
	d.ChangeRequests, err = changeRequests(ctx, s.DB, id, true)
	return d, err
}

func (s Service) project(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	d, err := s.ProjectFor(r.Context(), c.ID, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: d})
}

// Approve records a client approver's approval of a milestone that is waiting for it. One statement checks everything at once
// (this person is an approver of the milestone's own organization, the milestone asks for approval, and it is waiting), so two
// people approving together cannot both succeed.
func (s Service) Approve(ctx context.Context, userID, milestoneID, comment string) (Milestone, string, error) {
	if !uuidOK(milestoneID) {
		return Milestone{}, "", notFound()
	}
	comment, ok := cleanText(comment, 0, 1000, true)
	if !ok {
		return Milestone{}, "", invalid("Keep the comment to 1000 characters.", map[string]string{"comment": "Keep the comment to 1000 characters."})
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Milestone{}, "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var project string
	err = tx.QueryRowContext(ctx, `update project_milestones x set status = 'approved', approved_by = $1, approved_at = now(), approval_comment = nullif($3, '')
		from client_projects p
		where x.id = $2 and p.id = x.project_id and x.requires_approval and x.status = 'awaiting_approval'
		  and exists (select 1 from organization_members m join client_accounts a on a.id = m.user_id join organizations o on o.id = m.org_id
		              where m.user_id = $1 and m.org_id = p.org_id and m.role = 'approver' and m.is_active and a.is_active and o.status = 'active')
		returning x.project_id`, userID, milestoneID, comment).Scan(&project)
	if errors.Is(err, sql.ErrNoRows) {
		return Milestone{}, "", s.whyNotApproved(ctx, userID, milestoneID)
	}
	if err != nil {
		return Milestone{}, "", err
	}
	if err := audit(ctx, tx, Actor{ClientID: userID}, "portal.milestone_approved", "client_project", project, map[string]any{"milestoneId": milestoneID}); err != nil {
		return Milestone{}, "", err
	}
	m, err := scanMilestone(tx.QueryRowContext(ctx, `select `+milestoneCols+` from project_milestones where id = $1`, milestoneID))
	if err != nil {
		return Milestone{}, "", err
	}
	return m, project, tx.Commit()
}

// whyNotApproved explains a refused approval without revealing anything about milestones that are not the caller's.
func (s Service) whyNotApproved(ctx context.Context, userID, milestoneID string) error {
	var role, status string
	var requires bool
	err := s.DB.QueryRowContext(ctx, `select m.role::text, x.status::text, x.requires_approval
		from project_milestones x join client_projects p on p.id = x.project_id join organization_members m on m.org_id = p.org_id
		join client_accounts a on a.id = m.user_id join organizations o on o.id = p.org_id
		where x.id = $2 and m.user_id = $1 and m.is_active and a.is_active and o.status = 'active'`, userID, milestoneID).Scan(&role, &status, &requires)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound() // not theirs, or does not exist: the same answer
	}
	if err != nil {
		return err
	}
	switch {
	case role != "approver":
		return forbidden("Only an approver in your organization can approve milestones.")
	case !requires:
		return conflict("This milestone does not need approval.")
	case status == "approved":
		return conflict("This milestone has already been approved.")
	default:
		return conflict("This milestone is not waiting for approval yet.")
	}
}

func (s Service) approve(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	var in struct {
		Comment string `json:"comment"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := decodeJSON(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	m, project, err := s.Approve(r.Context(), c.ID, chi.URLParam(r, "id"), in.Comment)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Notify.Staff(project, EvClientApproved)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: m})
}

// ---------- accepting an invitation ----------

type AcceptResult struct {
	OrgID string `json:"organizationId"`
	Name  string `json:"organizationName"`
	Role  string `json:"role"`
}

// Accept turns an invitation into membership. It needs the secret from the invitation AND a signed-in account whose confirmed
// email is the invited address, so a forwarded or leaked link on its own grants nothing.
func (s Service) Accept(ctx context.Context, userID, token, fullName string) (AcceptResult, error) {
	var res AcceptResult
	token = strings.TrimSpace(token)
	if len(token) < 20 || len(token) > 200 {
		return res, gone() // cannot be a real token; same answer as an unknown one
	}
	name, ok := cleanText(fullName, 1, 120, false)
	if !ok {
		return res, invalid("Enter your name.", map[string]string{"fullName": "Enter your name (up to 120 characters)."})
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck
	var invID, orgID, email, role, orgName, orgStatus string
	var expires time.Time
	var accepted, revoked sql.NullTime
	err = tx.QueryRowContext(ctx, `select i.id, i.org_id, i.email, i.role::text, i.expires_at, i.accepted_at, i.revoked_at, o.name, o.status::text
		from client_invitations i join organizations o on o.id = i.org_id where i.token_hash = $1 for update of i`, HashToken(token)).Scan(&invID, &orgID, &email, &role, &expires, &accepted, &revoked, &orgName, &orgStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return res, gone()
	}
	if err != nil {
		return res, err
	}
	if accepted.Valid || revoked.Valid || time.Now().After(expires) || orgStatus != "active" {
		return res, gone()
	}
	var acctEmail sql.NullString
	var confirmed bool
	if err := tx.QueryRowContext(ctx, `select lower(email), email_confirmed_at is not null from auth.users where id = $1`, userID).Scan(&acctEmail, &confirmed); err != nil {
		return res, forbidden("Sign in with the email address this invitation was sent to.")
	}
	if !confirmed || !acctEmail.Valid || acctEmail.String != email {
		return res, forbidden("Sign in with the email address this invitation was sent to, and confirm it first.")
	}
	var isStaff bool
	if err := tx.QueryRowContext(ctx, `select exists (select 1 from profiles where id = $1)`, userID).Scan(&isStaff); err != nil {
		return res, err
	}
	if isStaff { // an account is a client OR staff, never both, so one sign-in cannot mix the two kinds of access
		return res, forbidden("This is a staff account. Staff cannot join a client organization with it: ask for the invitation to be sent to a different email address.")
	}
	var active sql.NullBool
	err = tx.QueryRowContext(ctx, `select is_active from client_accounts where id = $1`, userID).Scan(&active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return res, err
	}
	if active.Valid && !active.Bool {
		return res, forbidden("This account has been deactivated. Contact your project team.")
	}
	if !active.Valid { // first time: create the portal account (an existing one keeps the name it already has)
		if _, err := tx.ExecContext(ctx, `insert into client_accounts (id, full_name) values ($1, $2)`, userID, name); err != nil {
			return res, err
		}
	}
	if _, err := tx.ExecContext(ctx, `insert into organization_members (org_id, user_id, role) values ($1,$2,$3::client_role)
		on conflict (org_id, user_id) do update set role = excluded.role, is_active = true`, orgID, userID, role); err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `update client_invitations set accepted_at = now(), accepted_by = $2 where id = $1`, invID, userID); err != nil {
		return res, err
	}
	if err := audit(ctx, tx, Actor{ClientID: userID}, "portal.invitation_accepted", "organization", orgID, map[string]any{"role": role}); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return AcceptResult{OrgID: orgID, Name: orgName, Role: role}, nil
}

// Preview tells the holder of an invitation secret which organization is inviting them and for which address, so the accept page
// can say so before they sign in. It needs no account, exposes nothing beyond what the invitation email already said, and gives
// the same answer for every kind of invalid secret.
type PreviewResult struct {
	OrgName string `json:"organizationName"`
	Role    string `json:"role"`
	Email   string `json:"email"`
}

func (s Service) Preview(ctx context.Context, token string) (PreviewResult, error) {
	var p PreviewResult
	token = strings.TrimSpace(token)
	if len(token) < 20 || len(token) > 200 {
		return p, gone()
	}
	var expires time.Time
	var accepted, revoked sql.NullTime
	var status string
	err := s.DB.QueryRowContext(ctx, `select o.name, i.role::text, i.email, i.expires_at, i.accepted_at, i.revoked_at, o.status::text
		from client_invitations i join organizations o on o.id = i.org_id where i.token_hash = $1`, HashToken(token)).Scan(&p.OrgName, &p.Role, &p.Email, &expires, &accepted, &revoked, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return p, gone()
	}
	if err != nil {
		return p, err
	}
	if accepted.Valid || revoked.Valid || time.Now().After(expires) || status != "active" {
		return PreviewResult{}, gone()
	}
	return p, nil
}

func (s Service) preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := decodeJSON(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	p, err := s.Preview(r.Context(), in.Token)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: p})
}

func gone() *Problem {
	return &Problem{Status: http.StatusGone, Code: "invitation_invalid", Msg: "This invitation is not valid any more. It may have expired, been used or been withdrawn. Ask your project team for a new one."}
}

func (s Service) accept(w http.ResponseWriter, r *http.Request) {
	c, _ := ClientFrom(r.Context())
	var in struct {
		Token    string `json:"token"`
		FullName string `json:"fullName"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := decodeJSON(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	res, err := s.Accept(r.Context(), c.ID, in.Token, in.FullName)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: res})
}
