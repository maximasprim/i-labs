package portal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/primus-solutions/api/internal/settings"
)

// Staff is what owners, admins and project managers use (through the admin API) to run client work.
type Staff struct {
	DB     *sql.DB
	Notify *Notifier // optional: who is emailed when something new happens
}

const InviteLifetime = 7 * 24 * time.Hour

// ---------- organizations ----------

func (s Staff) ListOrgs(ctx context.Context, q, status string, page, size int) ([]Org, int, error) {
	args := []any{status, escapeLike(strings.TrimSpace(q))}
	where := `($1 = '' or o.status::text = $1) and ($2 = '' or o.name ilike '%' || $2 || '%')`
	var total int
	if err := s.DB.QueryRowContext(ctx, `select count(*) from organizations o where `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `select o.id, o.name, o.slug, o.status::text, o.created_at,
		(select count(*) from organization_members m where m.org_id = o.id and m.is_active),
		(select count(*) from client_projects p where p.org_id = o.id)
		from organizations o where `+where+` order by o.name, o.id limit $3 offset $4`, append(args, size, (page-1)*size)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Org{}
	for rows.Next() {
		var o Org
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.CreatedAt, &o.MemberCount, &o.ProjectCount); err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func (s Staff) CreateOrg(ctx context.Context, a Actor, name string) (Org, error) {
	name, ok := cleanText(name, 1, 120, false)
	if !ok {
		return Org{}, invalid("Enter the organization's name (up to 120 characters).", map[string]string{"name": "Enter a name up to 120 characters."})
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Org{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	base := slugify(name)
	var o Org
	for i := 0; i < 30; i++ {
		slug := base
		switch {
		case i == 1:
			slug = base + "-2"
		case i > 1:
			slug = fmt.Sprintf("%s-%d", base, i+1)
		}
		err = tx.QueryRowContext(ctx, `insert into organizations (name, slug, created_by) values ($1,$2,$3) on conflict (slug) do nothing
			returning id, name, slug, status::text, created_at`, name, slug, nullable(a.StaffID)).Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			continue // that address is taken, try the next
		}
		break
	}
	if err != nil {
		return Org{}, err
	}
	if o.ID == "" {
		return Org{}, conflict("Could not find a free address for that name. Try a more specific name.")
	}
	if err := audit(ctx, tx, a, "portal.org_created", "organization", o.ID, map[string]any{}); err != nil {
		return Org{}, err
	}
	return o, tx.Commit()
}

func (s Staff) GetOrg(ctx context.Context, id string) (OrgDetail, error) {
	var d OrgDetail
	err := s.DB.QueryRowContext(ctx, `select o.id, o.name, o.slug, o.status::text, o.created_at,
		(select count(*) from organization_members m where m.org_id = o.id and m.is_active),
		(select count(*) from client_projects p where p.org_id = o.id)
		from organizations o where o.id = $1`, id).Scan(&d.ID, &d.Name, &d.Slug, &d.Status, &d.CreatedAt, &d.MemberCount, &d.ProjectCount)
	if errors.Is(err, sql.ErrNoRows) {
		return d, notFound()
	}
	if err != nil {
		return d, err
	}
	d.Members, d.Invitations = []Member{}, []Invitation{}
	rows, err := s.DB.QueryContext(ctx, `select m.id, m.user_id, a.full_name, coalesce(u.email,''), m.role::text, m.is_active, m.created_at
		from organization_members m join client_accounts a on a.id = m.user_id left join auth.users u on u.id = m.user_id
		where m.org_id = $1 order by m.is_active desc, a.full_name, m.id`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.UserID, &m.FullName, &m.Email, &m.Role, &m.IsActive, &m.CreatedAt); err != nil {
			rows.Close()
			return d, err
		}
		d.Members = append(d.Members, m)
	}
	rows.Close()
	irows, err := s.DB.QueryContext(ctx, `select id, email, role::text, expires_at, created_at, expires_at < now()
		from client_invitations where org_id = $1 and accepted_at is null and revoked_at is null order by created_at desc`, id)
	if err != nil {
		return d, err
	}
	defer irows.Close()
	for irows.Next() {
		var i Invitation
		if err := irows.Scan(&i.ID, &i.Email, &i.Role, &i.ExpiresAt, &i.CreatedAt, &i.Expired); err != nil {
			return d, err
		}
		d.Invitations = append(d.Invitations, i)
	}
	return d, irows.Err()
}

type OrgPatch struct {
	Name   *string `json:"name"`
	Status *string `json:"status"`
}

// UpdateOrg renames or archives. Archiving takes effect at once: members stop seeing the organization's projects.
func (s Staff) UpdateOrg(ctx context.Context, a Actor, id string, p OrgPatch) (Org, error) {
	bad := map[string]string{}
	if p.Name != nil {
		n, ok := cleanText(*p.Name, 1, 120, false)
		if !ok {
			bad["name"] = "Enter a name up to 120 characters."
		}
		p.Name = &n
	}
	if p.Status != nil && *p.Status != "active" && *p.Status != "archived" {
		bad["status"] = "Use active or archived."
	}
	if p.Name == nil && p.Status == nil {
		bad["name"] = "Nothing to change."
	}
	if len(bad) > 0 {
		return Org{}, invalid("Some details need fixing.", bad)
	}
	var o Org
	// The counts are read from the row the update returned: a SELECT in the same statement would still see the old name and status.
	err := s.DB.QueryRowContext(ctx, `with u as (update organizations set name = coalesce($2, name), status = coalesce($3::organization_status, status) where id = $1 returning *)
		select u.id, u.name, u.slug, u.status::text, u.created_at,
		 (select count(*) from organization_members m where m.org_id = u.id and m.is_active), (select count(*) from client_projects p where p.org_id = u.id)
		from u`, id, p.Name, p.Status).Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.CreatedAt, &o.MemberCount, &o.ProjectCount)
	if errors.Is(err, sql.ErrNoRows) {
		return o, notFound()
	}
	if err != nil {
		return o, err
	}
	fields := []string{}
	if p.Name != nil {
		fields = append(fields, "name")
	}
	if p.Status != nil {
		fields = append(fields, "status:"+*p.Status)
	}
	return o, audit(ctx, s.DB, a, "portal.org_updated", "organization", id, map[string]any{"fields": fields})
}

// ---------- invitations and members ----------

// Invite creates a one-time invitation for an email address. The returned secret is shown to the caller once and is never stored.
func (s Staff) Invite(ctx context.Context, a Actor, orgID, email, role string) (Invitation, string, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	bad := map[string]string{}
	if !settings.PlainAddress(email) {
		bad["email"] = "Enter one email address, like name@company.com."
	}
	if !clientRoles[role] {
		bad["role"] = "Use member or approver."
	}
	if len(bad) > 0 {
		return Invitation{}, "", "", invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Invitation{}, "", "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var status, orgName string
	if err := tx.QueryRowContext(ctx, `select status::text, name from organizations where id = $1 for update`, orgID).Scan(&status, &orgName); errors.Is(err, sql.ErrNoRows) {
		return Invitation{}, "", "", notFound()
	} else if err != nil {
		return Invitation{}, "", "", err
	}
	if status != "active" {
		return Invitation{}, "", "", conflict("This organization is archived. Make it active before inviting anyone.")
	}
	var has bool
	if err := tx.QueryRowContext(ctx, `select exists (select 1 from organization_members m join auth.users u on u.id = m.user_id where m.org_id = $1 and lower(u.email) = $2 and m.is_active)`, orgID, email).Scan(&has); err != nil {
		return Invitation{}, "", "", err
	}
	if has {
		return Invitation{}, "", "", conflict("That person already has access to this organization.")
	}
	// An invitation that ran out is retired so a fresh one can be sent to the same address.
	if _, err := tx.ExecContext(ctx, `update client_invitations set revoked_at = now() where org_id = $1 and email = $2 and accepted_at is null and revoked_at is null and expires_at < now()`, orgID, email); err != nil {
		return Invitation{}, "", "", err
	}
	token, hash, err := NewToken()
	if err != nil {
		return Invitation{}, "", "", err
	}
	var inv Invitation
	err = tx.QueryRowContext(ctx, `insert into client_invitations (org_id, email, role, token_hash, expires_at, created_by) values ($1,$2,$3::client_role,$4,$5,$6)
		returning id, email, role::text, expires_at, created_at`, orgID, email, role, hash, time.Now().Add(InviteLifetime), nullable(a.StaffID)).Scan(&inv.ID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.CreatedAt)
	if isUnique(err) {
		return Invitation{}, "", "", conflict("An invitation to that address is already open. Revoke it first if you need to send a new one.")
	}
	if err != nil {
		return Invitation{}, "", "", err
	}
	if err := audit(ctx, tx, a, "portal.invitation_sent", "organization", orgID, map[string]any{"role": role}); err != nil {
		return Invitation{}, "", "", err
	}
	return inv, token, orgName, tx.Commit()
}

func (s Staff) RevokeInvitation(ctx context.Context, a Actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var org string
	err = tx.QueryRowContext(ctx, `update client_invitations set revoked_at = now() where id = $1 and accepted_at is null and revoked_at is null returning org_id`, id).Scan(&org)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return err
	}
	if err := audit(ctx, tx, a, "portal.invitation_revoked", "organization", org, map[string]any{}); err != nil {
		return err
	}
	return tx.Commit()
}

type MemberPatch struct {
	Role     *string `json:"role"`
	IsActive *bool   `json:"isActive"`
}

func (s Staff) UpdateMember(ctx context.Context, a Actor, id string, p MemberPatch) (Member, error) {
	if p.Role == nil && p.IsActive == nil {
		return Member{}, invalid("Nothing to change.", map[string]string{"role": "Nothing to change."})
	}
	if p.Role != nil && !clientRoles[*p.Role] {
		return Member{}, invalid("Some details need fixing.", map[string]string{"role": "Use member or approver."})
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Member{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	var m Member
	var org, oldRole string
	var oldActive bool
	err = tx.QueryRowContext(ctx, `select m.org_id, m.role::text, m.is_active from organization_members m where m.id = $1 for update`, id).Scan(&org, &oldRole, &oldActive)
	if errors.Is(err, sql.ErrNoRows) {
		return m, notFound()
	}
	if err != nil {
		return m, err
	}
	err = tx.QueryRowContext(ctx, `with u as (update organization_members set role = coalesce($2::client_role, role), is_active = coalesce($3, is_active) where id = $1 returning *)
		select u.id, u.user_id, a.full_name, coalesce(x.email,''), u.role::text, u.is_active, u.created_at
		from u join client_accounts a on a.id = u.user_id left join auth.users x on x.id = u.user_id`, id, p.Role, p.IsActive).Scan(&m.ID, &m.UserID, &m.FullName, &m.Email, &m.Role, &m.IsActive, &m.CreatedAt)
	if err != nil {
		return m, err
	}
	if err := audit(ctx, tx, a, "portal.member_changed", "organization", org, map[string]any{"from": map[string]any{"role": oldRole, "isActive": oldActive}, "to": map[string]any{"role": m.Role, "isActive": m.IsActive}}); err != nil {
		return m, err
	}
	return m, tx.Commit()
}

// ---------- projects ----------

type ProjectInput struct {
	OrganizationID string  `json:"organizationId"`
	Name           string  `json:"name"`
	Summary        string  `json:"summary"`
	Status         string  `json:"status"`
	StartsOn       *string `json:"startsOn"`
	TargetDate     *string `json:"targetDate"`
	ManagerID      *string `json:"managerId"`
}

type ProjectPatch struct {
	Name       *string `json:"name"`
	Summary    *string `json:"summary"`
	Status     *string `json:"status"`
	StartsOn   *string `json:"startsOn"` // an empty string clears it
	TargetDate *string `json:"targetDate"`
	ManagerID  *string `json:"managerId"` // an empty string clears it
}

func datePtr(v *string, field string, bad map[string]string) (any, bool) {
	if v == nil {
		return nil, false
	}
	if *v == "" {
		return nil, true
	}
	if _, ok := parseDate(*v); !ok {
		bad[field] = "Use a date like 2026-03-31."
		return nil, true
	}
	return *v, true
}

func (s Staff) checkManager(ctx context.Context, id string, bad map[string]string) {
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `select exists (select 1 from profiles where id::text = $1 and is_active and role in ('owner','admin','project_manager'))`, id).Scan(&ok); err != nil || !ok {
		bad["managerId"] = "Choose an active owner, admin or project manager."
	}
}

func (s Staff) CreateProject(ctx context.Context, a Actor, in ProjectInput) (ProjectDetail, error) {
	bad := map[string]string{}
	name, ok := cleanText(in.Name, 1, 160, false)
	if !ok {
		bad["name"] = "Enter a name up to 160 characters."
	}
	summary, ok := cleanText(in.Summary, 0, 2000, true)
	if !ok {
		bad["summary"] = "Up to 2000 characters, no special characters."
	}
	if in.Status == "" {
		in.Status = "planning"
	}
	if !projectStatuses[in.Status] {
		bad["status"] = "Use planning, active, on_hold, completed or cancelled."
	}
	starts, _ := datePtr(in.StartsOn, "startsOn", bad)
	target, _ := datePtr(in.TargetDate, "targetDate", bad)
	if in.StartsOn != nil && in.TargetDate != nil && bad["startsOn"] == "" && bad["targetDate"] == "" && *in.StartsOn != "" && *in.TargetDate != "" && *in.TargetDate < *in.StartsOn {
		bad["targetDate"] = "The target date cannot be before the start date."
	}
	var mgr any
	if in.ManagerID != nil && *in.ManagerID != "" {
		s.checkManager(ctx, *in.ManagerID, bad)
		mgr = *in.ManagerID
	}
	if !uuidOK(in.OrganizationID) {
		bad["organizationId"] = "Choose the organization this project is for."
	}
	if len(bad) > 0 {
		return ProjectDetail{}, invalid("Some details need fixing.", bad)
	}
	var status string
	if err := s.DB.QueryRowContext(ctx, `select status::text from organizations where id = $1`, in.OrganizationID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return ProjectDetail{}, invalid("Choose the organization this project is for.", map[string]string{"organizationId": "That organization was not found."})
	} else if err != nil {
		return ProjectDetail{}, err
	}
	if status != "active" {
		return ProjectDetail{}, conflict("This organization is archived. Make it active before adding projects.")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return ProjectDetail{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	var id string
	if err := tx.QueryRowContext(ctx, `insert into client_projects (org_id, name, summary, status, starts_on, target_date, manager_id, created_by)
		values ($1,$2,$3,$4::client_project_status,$5::date,$6::date,$7,$8) returning id`, in.OrganizationID, name, summary, in.Status, starts, target, mgr, nullable(a.StaffID)).Scan(&id); err != nil {
		return ProjectDetail{}, err
	}
	if err := audit(ctx, tx, a, "portal.project_created", "client_project", id, map[string]any{"organizationId": in.OrganizationID, "status": in.Status}); err != nil {
		return ProjectDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return ProjectDetail{}, err
	}
	return s.GetProject(ctx, id)
}

func (s Staff) UpdateProject(ctx context.Context, a Actor, id string, p ProjectPatch) (ProjectDetail, error) {
	bad := map[string]string{}
	var name, summary any
	if p.Name != nil {
		n, ok := cleanText(*p.Name, 1, 160, false)
		if !ok {
			bad["name"] = "Enter a name up to 160 characters."
		}
		name = n
	}
	if p.Summary != nil {
		v, ok := cleanText(*p.Summary, 0, 2000, true)
		if !ok {
			bad["summary"] = "Up to 2000 characters, no special characters."
		}
		summary = v
	}
	if p.Status != nil && !projectStatuses[*p.Status] {
		bad["status"] = "Use planning, active, on_hold, completed or cancelled."
	}
	starts, setStart := datePtr(p.StartsOn, "startsOn", bad)
	target, setTarget := datePtr(p.TargetDate, "targetDate", bad)
	var mgr any
	setMgr := p.ManagerID != nil
	if setMgr && *p.ManagerID != "" {
		s.checkManager(ctx, *p.ManagerID, bad)
		mgr = *p.ManagerID
	}
	if p.Name == nil && p.Summary == nil && p.Status == nil && !setStart && !setTarget && !setMgr {
		bad["name"] = "Nothing to change."
	}
	if len(bad) > 0 {
		return ProjectDetail{}, invalid("Some details need fixing.", bad)
	}
	var status any
	if p.Status != nil {
		status = *p.Status
	}
	res, err := s.DB.ExecContext(ctx, `update client_projects set
		name = coalesce($2, name), summary = coalesce($3, summary), status = coalesce($4::client_project_status, status),
		starts_on = case when $5 then $6::date else starts_on end, target_date = case when $7 then $8::date else target_date end,
		manager_id = case when $9 then $10::uuid else manager_id end where id = $1`, id, name, summary, status, setStart, starts, setTarget, target, setMgr, mgr)
	if err != nil {
		if strings.Contains(err.Error(), "client_projects_check") {
			return ProjectDetail{}, invalid("The target date cannot be before the start date.", map[string]string{"targetDate": "The target date cannot be before the start date."})
		}
		return ProjectDetail{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ProjectDetail{}, notFound()
	}
	if err := audit(ctx, s.DB, a, "portal.project_updated", "client_project", id, map[string]any{"status": status}); err != nil {
		return ProjectDetail{}, err
	}
	return s.GetProject(ctx, id)
}

const projectCols = `p.id, p.org_id, o.name, p.name, p.summary, p.status::text, to_char(p.starts_on,'YYYY-MM-DD'), to_char(p.target_date,'YYYY-MM-DD'),
	p.manager_id::text, mg.full_name,
	(select count(*) from project_milestones x where x.project_id = p.id),
	(select count(*) from project_milestones x where x.project_id = p.id and x.status in ('approved','done')), p.created_at, p.updated_at`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var starts, target, mid, mname sql.NullString
	if err := sc.Scan(&p.ID, &p.OrgID, &p.OrgName, &p.Name, &p.Summary, &p.Status, &starts, &target, &mid, &mname, &p.MilestonesTotal, &p.MilestonesDone, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return p, err
	}
	p.StartsOn, p.TargetDate, p.ManagerID, p.ManagerName = ns(starts), ns(target), ns(mid), ns(mname)
	return p, nil
}

func (s Staff) ListProjects(ctx context.Context, orgID, status, q string, page, size int) ([]Project, int, error) {
	args := []any{orgID, status, escapeLike(strings.TrimSpace(q))}
	where := `($1 = '' or p.org_id::text = $1) and ($2 = '' or p.status::text = $2) and ($3 = '' or p.name ilike '%' || $3 || '%')`
	var total int
	if err := s.DB.QueryRowContext(ctx, `select count(*) from client_projects p where `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `select `+projectCols+` from client_projects p join organizations o on o.id = p.org_id left join profiles mg on mg.id = p.manager_id
		where `+where+` order by p.created_at desc, p.id limit $4 offset $5`, append(args, size, (page-1)*size)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// GetProject is the staff view: everything, including drafts.
func (s Staff) GetProject(ctx context.Context, id string) (ProjectDetail, error) {
	var d ProjectDetail
	p, err := scanProject(s.DB.QueryRowContext(ctx, `select `+projectCols+` from client_projects p join organizations o on o.id = p.org_id left join profiles mg on mg.id = p.manager_id where p.id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, notFound()
	}
	if err != nil {
		return d, err
	}
	d.Project = p
	if d.Milestones, err = milestones(ctx, s.DB, id, nil); err != nil {
		return d, err
	}
	rows, err := s.DB.QueryContext(ctx, `select id, title, body, published_at, created_at from project_updates where project_id = $1 order by coalesce(published_at, created_at) desc, id`, id)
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
		if pub.Valid {
			u.PublishedAt = &pub.Time
		}
		d.Updates = append(d.Updates, u)
	}
	rows.Close()
	if d.Documents, err = documents(ctx, s.DB, id, false, false); err != nil {
		return d, err
	}
	if d.Messages, err = messages(ctx, s.DB, id); err != nil {
		return d, err
	}
	d.ChangeRequests, err = changeRequests(ctx, s.DB, id, false)
	return d, err
}

// ---------- milestones ----------

type MilestoneInput struct {
	Title            string  `json:"title"`
	Description      string  `json:"description"`
	DueOn            *string `json:"dueOn"`
	Status           string  `json:"status"`
	SortOrder        *int    `json:"sortOrder"`
	RequiresApproval bool    `json:"requiresApproval"`
}

type MilestonePatch struct {
	Title            *string `json:"title"`
	Description      *string `json:"description"`
	DueOn            *string `json:"dueOn"`
	Status           *string `json:"status"`
	SortOrder        *int    `json:"sortOrder"`
	RequiresApproval *bool   `json:"requiresApproval"`
}

func statusRule(status string, requires bool, bad map[string]string) {
	if status == "approved" {
		bad["status"] = "Only a client approver can approve a milestone."
	} else if !milestoneStatuses[status] {
		bad["status"] = "Use upcoming, in_progress, awaiting_approval or done."
	} else if status == "awaiting_approval" && !requires {
		bad["status"] = "Only a milestone that needs approval can be waiting for it."
	}
}

func (s Staff) CreateMilestone(ctx context.Context, a Actor, projectID string, in MilestoneInput) (Milestone, error) {
	bad := map[string]string{}
	title, ok := cleanText(in.Title, 1, 160, false)
	if !ok {
		bad["title"] = "Enter a title up to 160 characters."
	}
	desc, ok := cleanText(in.Description, 0, 2000, true)
	if !ok {
		bad["description"] = "Up to 2000 characters, no special characters."
	}
	if in.Status == "" {
		in.Status = "upcoming"
	}
	statusRule(in.Status, in.RequiresApproval, bad)
	due, _ := datePtr(in.DueOn, "dueOn", bad)
	if len(bad) > 0 {
		return Milestone{}, invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Milestone{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	var exists bool
	if err := tx.QueryRowContext(ctx, `select exists (select 1 from client_projects where id = $1)`, projectID).Scan(&exists); err != nil || !exists {
		if err != nil {
			return Milestone{}, err
		}
		return Milestone{}, notFound()
	}
	var order any
	if in.SortOrder != nil {
		order = *in.SortOrder
	}
	row := tx.QueryRowContext(ctx, `insert into project_milestones (project_id, title, description, due_on, status, sort_order, requires_approval)
		values ($1,$2,$3,$4::date,$5::milestone_status, coalesce($6::int, (select coalesce(max(sort_order),0) + 10 from project_milestones where project_id = $1)), $7)
		returning `+milestoneCols, projectID, title, desc, due, in.Status, order, in.RequiresApproval)
	m, err := scanMilestone(row)
	if err != nil {
		return Milestone{}, err
	}
	if err := audit(ctx, tx, a, "portal.milestone_created", "client_project", projectID, map[string]any{"milestoneId": m.ID, "status": m.Status}); err != nil {
		return Milestone{}, err
	}
	if err := tx.Commit(); err != nil {
		return Milestone{}, err
	}
	if m.Status == "awaiting_approval" {
		s.Notify.Clients(projectID, EvAwaiting)
	}
	return m, nil
}

func (s Staff) UpdateMilestone(ctx context.Context, a Actor, id string, p MilestonePatch) (Milestone, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Milestone{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	var project, curStatus string
	var curReq bool
	err = tx.QueryRowContext(ctx, `select project_id, status::text, requires_approval from project_milestones where id = $1 for update`, id).Scan(&project, &curStatus, &curReq)
	if errors.Is(err, sql.ErrNoRows) {
		return Milestone{}, notFound()
	}
	if err != nil {
		return Milestone{}, err
	}
	if curStatus == "approved" {
		return Milestone{}, conflict("This milestone has been approved by the client and can no longer be changed.")
	}
	bad := map[string]string{}
	var title, desc, status, order any
	if p.Title != nil {
		t, ok := cleanText(*p.Title, 1, 160, false)
		if !ok {
			bad["title"] = "Enter a title up to 160 characters."
		}
		title = t
	}
	if p.Description != nil {
		d, ok := cleanText(*p.Description, 0, 2000, true)
		if !ok {
			bad["description"] = "Up to 2000 characters, no special characters."
		}
		desc = d
	}
	newStatus, newReq := curStatus, curReq
	if p.Status != nil {
		newStatus, status = *p.Status, *p.Status
	}
	if p.RequiresApproval != nil {
		newReq = *p.RequiresApproval
	}
	if p.Status != nil || p.RequiresApproval != nil {
		statusRule(newStatus, newReq, bad)
	}
	if p.SortOrder != nil {
		order = *p.SortOrder
	}
	due, setDue := datePtr(p.DueOn, "dueOn", bad)
	if p.Title == nil && p.Description == nil && p.Status == nil && p.SortOrder == nil && p.RequiresApproval == nil && !setDue {
		bad["title"] = "Nothing to change."
	}
	if len(bad) > 0 {
		return Milestone{}, invalid("Some details need fixing.", bad)
	}
	m, err := scanMilestone(tx.QueryRowContext(ctx, `update project_milestones set title = coalesce($2, title), description = coalesce($3, description),
		status = coalesce($4::milestone_status, status), sort_order = coalesce($5::int, sort_order), requires_approval = coalesce($6, requires_approval),
		due_on = case when $7 then $8::date else due_on end where id = $1 returning `+milestoneCols, id, title, desc, status, order, p.RequiresApproval, setDue, due))
	if err != nil {
		return Milestone{}, err
	}
	if err := audit(ctx, tx, a, "portal.milestone_updated", "client_project", project, map[string]any{"milestoneId": id, "status": m.Status}); err != nil {
		return Milestone{}, err
	}
	if err := tx.Commit(); err != nil {
		return Milestone{}, err
	}
	if m.Status == "awaiting_approval" && curStatus != "awaiting_approval" {
		s.Notify.Clients(project, EvAwaiting)
	}
	return m, nil
}

func (s Staff) DeleteMilestone(ctx context.Context, a Actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var project, status string
	err = tx.QueryRowContext(ctx, `select project_id, status::text from project_milestones where id = $1 for update`, id).Scan(&project, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return err
	}
	if status == "approved" {
		return conflict("This milestone has been approved by the client, so it is kept as a record and cannot be deleted.")
	}
	if _, err := tx.ExecContext(ctx, `delete from project_milestones where id = $1`, id); err != nil {
		return err
	}
	if err := audit(ctx, tx, a, "portal.milestone_deleted", "client_project", project, map[string]any{"milestoneId": id}); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- progress updates ----------

type UpdateInput struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	Publish bool   `json:"publish"`
}

type UpdatePatch struct {
	Title   *string `json:"title"`
	Body    *string `json:"body"`
	Publish *bool   `json:"publish"` // true publishes a draft now; false takes a published update back to draft
}

func (s Staff) CreateUpdate(ctx context.Context, a Actor, projectID string, in UpdateInput) (Update, error) {
	bad := map[string]string{}
	title, ok := cleanText(in.Title, 1, 160, false)
	if !ok {
		bad["title"] = "Enter a title up to 160 characters."
	}
	body, ok := cleanText(in.Body, 1, 5000, true)
	if !ok {
		bad["body"] = "Write the update, up to 5000 characters."
	}
	if len(bad) > 0 {
		return Update{}, invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Update{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	var u Update
	var pub sql.NullTime
	err = tx.QueryRowContext(ctx, `insert into project_updates (project_id, title, body, published_at, author_id)
		select $1, $2, $3, case when $4 then now() end, $5 where exists (select 1 from client_projects where id = $1)
		returning id, title, body, published_at, created_at`, projectID, title, body, in.Publish, nullable(a.StaffID)).Scan(&u.ID, &u.Title, &u.Body, &pub, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Update{}, notFound()
	}
	if err != nil {
		return Update{}, err
	}
	if pub.Valid {
		u.PublishedAt = &pub.Time
	}
	if err := audit(ctx, tx, a, "portal.update_created", "client_project", projectID, map[string]any{"updateId": u.ID, "published": in.Publish}); err != nil {
		return Update{}, err
	}
	if err := tx.Commit(); err != nil {
		return Update{}, err
	}
	if in.Publish {
		s.Notify.Clients(projectID, EvUpdate)
	}
	return u, nil
}

func (s Staff) UpdateUpdate(ctx context.Context, a Actor, id string, p UpdatePatch) (Update, error) {
	bad := map[string]string{}
	var title, body any
	if p.Title != nil {
		t, ok := cleanText(*p.Title, 1, 160, false)
		if !ok {
			bad["title"] = "Enter a title up to 160 characters."
		}
		title = t
	}
	if p.Body != nil {
		b, ok := cleanText(*p.Body, 1, 5000, true)
		if !ok {
			bad["body"] = "Write the update, up to 5000 characters."
		}
		body = b
	}
	if p.Title == nil && p.Body == nil && p.Publish == nil {
		bad["title"] = "Nothing to change."
	}
	if len(bad) > 0 {
		return Update{}, invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Update{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	var u Update
	var pub sql.NullTime
	var project string
	setPub := p.Publish != nil
	publish := p.Publish != nil && *p.Publish
	var wasPublished bool
	if err := tx.QueryRowContext(ctx, `select published_at is not null from project_updates where id = $1 for update`, id).Scan(&wasPublished); errors.Is(err, sql.ErrNoRows) {
		return Update{}, notFound()
	} else if err != nil {
		return Update{}, err
	}
	err = tx.QueryRowContext(ctx, `update project_updates set title = coalesce($2, title), body = coalesce($3, body),
		published_at = case when not $4 then published_at when $5 then coalesce(published_at, now()) else null end where id = $1
		returning id, project_id, title, body, published_at, created_at`, id, title, body, setPub, publish).Scan(&u.ID, &project, &u.Title, &u.Body, &pub, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Update{}, notFound()
	}
	if err != nil {
		return Update{}, err
	}
	if pub.Valid {
		u.PublishedAt = &pub.Time
	}
	if err := audit(ctx, tx, a, "portal.update_changed", "client_project", project, map[string]any{"updateId": id, "published": u.PublishedAt != nil}); err != nil {
		return Update{}, err
	}
	if err := tx.Commit(); err != nil {
		return Update{}, err
	}
	if !wasPublished && u.PublishedAt != nil {
		s.Notify.Clients(project, EvUpdate)
	}
	return u, nil
}

// ---------- shared ----------

const milestoneCols = `id, title, description, to_char(due_on,'YYYY-MM-DD'), status::text, sort_order, requires_approval, approved_at,
	(select full_name from client_accounts where id = approved_by), approval_comment`

func scanMilestone(sc interface{ Scan(...any) error }) (Milestone, error) {
	var m Milestone
	var due, by, comment sql.NullString
	var at sql.NullTime
	if err := sc.Scan(&m.ID, &m.Title, &m.Description, &due, &m.Status, &m.SortOrder, &m.RequiresApproval, &at, &by, &comment); err != nil {
		return m, err
	}
	m.DueOn, m.ApprovedBy, m.ApprovalComment = ns(due), ns(by), ns(comment)
	if at.Valid {
		m.ApprovedAt = &at.Time
	}
	return m, nil
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// milestones lists a project's milestones in order. approverOf, when set, marks which ones that client may approve right now.
func milestones(ctx context.Context, q queryer, projectID string, approverOf *bool) ([]Milestone, error) {
	rows, err := q.QueryContext(ctx, `select `+milestoneCols+` from project_milestones where project_id = $1 order by sort_order, created_at, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Milestone{}
	for rows.Next() {
		m, err := scanMilestone(rows)
		if err != nil {
			return nil, err
		}
		if approverOf != nil {
			can := *approverOf && m.RequiresApproval && m.Status == "awaiting_approval"
			m.CanApprove = &can
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func ns(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func uuidOK(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
				return false
			}
		}
	}
	return true
}
