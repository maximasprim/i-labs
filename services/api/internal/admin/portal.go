package admin

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/portal"
)

// Client portal administration. Owners, admins and project managers run client work; nobody else here can see or change it.

var portalRoles = []string{"owner", "admin", "project_manager"}

func (s Service) portalRoutes(r chi.Router) {
	r.Use(authRequire(portalRoles...))
	r.Get("/portal/managers", s.listManagers)
	// Money: owners and admins only.
	r.With(auth.RequireRole("owner", "admin")).Get("/portal/projects/{id}/invoices", s.listInvoices)
	r.With(auth.RequireRole("owner", "admin")).Post("/portal/projects/{id}/invoices", s.createInvoice)
	r.With(auth.RequireRole("owner", "admin")).Patch("/portal/invoices/{id}", s.setInvoice)
	r.Get("/portal/organizations", s.listOrgs)
	r.Post("/portal/organizations", s.createOrg)
	r.Get("/portal/organizations/{id}", s.getOrg)
	r.Patch("/portal/organizations/{id}", s.patchOrg)
	r.Post("/portal/organizations/{id}/invitations", s.inviteClient)
	r.Delete("/portal/invitations/{id}", s.revokeInvitation)
	r.Patch("/portal/members/{id}", s.patchMember)
	r.Get("/portal/projects", s.listClientProjects)
	r.Post("/portal/projects", s.createClientProject)
	r.Get("/portal/projects/{id}", s.getClientProject)
	r.Patch("/portal/projects/{id}", s.patchClientProject)
	r.Post("/portal/projects/{id}/milestones", s.createMilestone)
	r.Patch("/portal/milestones/{id}", s.patchMilestone)
	r.Delete("/portal/milestones/{id}", s.deleteMilestone)
	r.Post("/portal/projects/{id}/updates", s.createProjectUpdate)
	r.Patch("/portal/updates/{id}", s.patchProjectUpdate)
	s.collabRoutes(r)
}

func (s Service) pstaff() portal.Staff { return portal.Staff{DB: s.DB, Notify: s.Notifier} }

func (s Service) actor(r *http.Request) portal.Actor { return portal.Actor{StaffID: me(r).ID} }

// failP reports a portal problem as the API's usual error, and anything else as a server error.
func (s Service) failP(w http.ResponseWriter, err error) {
	if p, ok := portal.AsProblem(err); ok {
		s.fail(w, httpErr{status: p.Status, code: p.Code, msg: p.Msg, fields: p.Fields})
		return
	}
	s.fail(w, err)
}

// pid returns the path id, or answers "not found" for anything that is not a well-formed id.
func (s Service) pid(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return "", false
	}
	return id, true
}

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}
func created(w http.ResponseWriter, v any) {
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: v})
}

func (s Service) listOrgs(w http.ResponseWriter, r *http.Request) {
	page, size := paging(r)
	rows, total, err := s.pstaff().ListOrgs(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("status"), page, size)
	if err != nil {
		s.failP(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: rows, Meta: pageMeta{page, size, total}})
}

func (s Service) createOrg(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	o, err := s.pstaff().CreateOrg(r.Context(), s.actor(r), in.Name)
	if err != nil {
		s.failP(w, err)
		return
	}
	created(w, o)
}

func (s Service) getOrg(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	d, err := s.pstaff().GetOrg(r.Context(), id)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, d)
}

func (s Service) patchOrg(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.OrgPatch
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	o, err := s.pstaff().UpdateOrg(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, o)
}

// inviteReply is shown once, when the invitation is created. The link holds the only copy of the secret.
type inviteReply struct {
	Invitation portal.Invitation `json:"invitation"`
	AcceptURL  string            `json:"acceptUrl"`
	Emailed    bool              `json:"emailed"`
}

func (s Service) inviteClient(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	inv, token, orgName, err := s.pstaff().Invite(r.Context(), s.actor(r), id, in.Email, in.Role)
	if err != nil {
		s.failP(w, err)
		return
	}
	link := strings.TrimRight(s.SiteURL, "/") + "/portal/accept?token=" + url.QueryEscape(token)
	sent := false
	if s.Sender != nil {
		msg := email.Message{To: inv.Email, Subject: "Your invitation to the client portal",
			Text: fmt.Sprintf("You have been invited to the client portal for %s.\n\nOpen this link, sign in or create an account with this email address, and accept the invitation:\n%s\n\nThe link works once and expires on %s. If you were not expecting this, you can ignore it.\n",
				orgName, link, inv.ExpiresAt.UTC().Format(time.DateOnly))}
		if err := s.Sender.Send(r.Context(), msg); err != nil {
			s.Log.Error("invitation email failed", "err", err) // the staff member still has the link to share
		} else {
			sent = true
		}
	}
	created(w, inviteReply{Invitation: inv, AcceptURL: link, Emailed: sent})
}

func (s Service) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	if err := s.pstaff().RevokeInvitation(r.Context(), s.actor(r), id); err != nil {
		s.failP(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s Service) patchMember(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.MemberPatch
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	m, err := s.pstaff().UpdateMember(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, m)
}

func (s Service) listClientProjects(w http.ResponseWriter, r *http.Request) {
	page, size := paging(r)
	q := r.URL.Query()
	org := q.Get("organizationId")
	if org != "" && !uuidRe.MatchString(org) {
		s.fail(w, invalid("Use a valid organization id.", map[string]string{"organizationId": "Use a valid organization id."}))
		return
	}
	rows, total, err := s.pstaff().ListProjects(r.Context(), org, q.Get("status"), q.Get("q"), page, size)
	if err != nil {
		s.failP(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: rows, Meta: pageMeta{page, size, total}})
}

func (s Service) createClientProject(w http.ResponseWriter, r *http.Request) {
	var in portal.ProjectInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	d, err := s.pstaff().CreateProject(r.Context(), s.actor(r), in)
	if err != nil {
		s.failP(w, err)
		return
	}
	created(w, d)
}

func (s Service) getClientProject(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	d, err := s.pstaff().GetProject(r.Context(), id)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, d)
}

func (s Service) patchClientProject(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.ProjectPatch
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	d, err := s.pstaff().UpdateProject(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, d)
}

func (s Service) createMilestone(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.MilestoneInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	m, err := s.pstaff().CreateMilestone(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	created(w, m)
}

func (s Service) patchMilestone(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.MilestonePatch
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	m, err := s.pstaff().UpdateMilestone(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, m)
}

func (s Service) deleteMilestone(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	if err := s.pstaff().DeleteMilestone(r.Context(), s.actor(r), id); err != nil {
		s.failP(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s Service) createProjectUpdate(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.UpdateInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	u, err := s.pstaff().CreateUpdate(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	created(w, u)
}

func (s Service) patchProjectUpdate(w http.ResponseWriter, r *http.Request) {
	id, good := s.pid(w, r)
	if !good {
		return
	}
	var in portal.UpdatePatch
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	u, err := s.pstaff().UpdateUpdate(r.Context(), s.actor(r), id, in)
	if err != nil {
		s.failP(w, err)
		return
	}
	ok(w, u)
}

var authRequire = auth.RequireRole

// listManagers is who can be put in charge of a client project: active owners, admins and project managers.
func (s Service) listManagers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `select id, full_name, role::text from profiles where is_active and role in ('owner','admin','project_manager') order by full_name, id`)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	type manager struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Role string `json:"role"`
	}
	out := []manager{}
	for rows.Next() {
		var m manager
		if err := rows.Scan(&m.ID, &m.Name, &m.Role); err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, m)
	}
	ok(w, out)
}
