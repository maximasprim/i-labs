package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/httpx"
)

var teamRoles = map[string]bool{"owner": true, "admin": true, "editor": true, "sales": true, "project_manager": true}

type Member struct {
	ID         string     `json:"id"`
	Email      string     `json:"email"`
	FullName   string     `json:"fullName"`
	Role       string     `json:"role"`
	IsActive   bool       `json:"isActive"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastActive *time.Time `json:"lastActive"`
}

const memberCols = `p.id, coalesce(u.email,''), p.full_name, p.role::text, p.is_active, p.created_at, (select max(a.created_at) from audit_logs a where a.actor_id = p.id)`

func scanMember(sc interface{ Scan(...any) error }) (Member, error) {
	var m Member
	var last sql.NullTime
	err := sc.Scan(&m.ID, &m.Email, &m.FullName, &m.Role, &m.IsActive, &m.CreatedAt, &last)
	if last.Valid {
		m.LastActive = &last.Time
	}
	return m, err
}

// canManage says whether the acting member may change the target's access.
// Owners manage everyone. Admins manage editors and sales only. Nobody changes their own access.
func canManage(actor auth.User, targetID, targetRole string) bool {
	if actor.ID == targetID {
		return false
	}
	switch actor.Role {
	case "owner":
		return true
	case "admin":
		return targetRole == "editor" || targetRole == "sales" || targetRole == "project_manager"
	}
	return false
}

// canGrant says whether the acting member may give someone this role.
func canGrant(actor auth.User, role string) bool {
	switch actor.Role {
	case "owner":
		return teamRoles[role]
	case "admin":
		return role == "editor" || role == "sales" || role == "project_manager"
	}
	return false
}

func (s Service) listTeam(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `select `+memberCols+` from profiles p left join auth.users u on u.id = p.id order by p.is_active desc, p.full_name, p.id`)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, m)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

// addMember gives an existing sign-in account staff access. Creating the sign-in account itself (the invitation)
// happens in Supabase, so this never handles passwords.
func (s Service) addMember(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		FullName string `json:"fullName"`
		Role     string `json:"role"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	actor := me(r)
	p := problems{}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if _, err := mail.ParseAddress(email); err != nil || len(email) > 200 {
		p["email"] = "Enter the email address they sign in with."
	}
	name := strings.TrimSpace(in.FullName)
	if n := utf8.RuneCountInString(name); n < 2 || n > 120 {
		p["fullName"] = "Enter their full name."
	}
	if !teamRoles[in.Role] {
		p["role"] = "Choose owner, admin, editor or sales."
	} else if !canGrant(actor, in.Role) {
		s.fail(w, httpErr{status: http.StatusForbidden, code: "forbidden", msg: "You can only add editors and sales staff.", fields: map[string]string{"role": "You cannot grant this role."}})
		return
	}
	if err := p.err(); err != nil {
		s.fail(w, err)
		return
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	var uid string
	if err := tx.QueryRowContext(ctx, `select id from auth.users where lower(email) = $1`, email).Scan(&uid); errors.Is(err, sql.ErrNoRows) {
		s.fail(w, invalid("There is no sign-in account with that email. Invite them in Supabase (Authentication) first, then add them here.", map[string]string{"email": "No sign-in account with this email yet."}))
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `insert into profiles (id, full_name, role) values ($1,$2,$3::admin_role)`, uid, name, in.Role); err != nil {
		if isUnique(err) {
			s.fail(w, httpErr{status: http.StatusConflict, code: "already_member", msg: "That person already has staff access.", fields: map[string]string{"email": "Already a team member."}})
			return
		}
		s.fail(w, err)
		return
	}
	if err := audit(ctx, tx, actor.ID, "team.member_added", "team", uid, map[string]string{"role": in.Role}); err != nil {
		s.fail(w, err)
		return
	}
	m, err := scanMember(tx.QueryRowContext(ctx, `select `+memberCols+` from profiles p left join auth.users u on u.id = p.id where p.id = $1`, uid))
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: m})
}

// updateMember changes someone's role, name or active state, with safeguards against lock-out and escalation.
func (s Service) updateMember(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var in struct {
		Role     *string `json:"role"`
		IsActive *bool   `json:"isActive"`
		FullName *string `json:"fullName"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	actor := me(r)
	p := problems{}
	if in.Role != nil && !teamRoles[*in.Role] {
		p["role"] = "Choose owner, admin, editor or sales."
	}
	if in.FullName != nil {
		if n := utf8.RuneCountInString(strings.TrimSpace(*in.FullName)); n < 2 || n > 120 {
			p["fullName"] = "Enter their full name."
		}
	}
	if in.Role == nil && in.IsActive == nil && in.FullName == nil {
		p["role"] = "Nothing to change."
	}
	if err := p.err(); err != nil {
		s.fail(w, err)
		return
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	// Lock all owners so two simultaneous changes cannot both remove the last one.
	if _, err := tx.ExecContext(ctx, `select 1 from profiles where role = 'owner' for update`); err != nil {
		s.fail(w, err)
		return
	}
	var curRole, curName string
	var curActive bool
	if err := tx.QueryRowContext(ctx, `select role::text, is_active, full_name from profiles where id = $1 for update`, id).Scan(&curRole, &curActive, &curName); errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if actor.ID == id && (in.Role != nil || in.IsActive != nil) {
		s.fail(w, httpErr{status: http.StatusConflict, code: "own_access", msg: "You cannot change your own role or deactivate yourself. Ask another owner."})
		return
	}
	if actor.ID != id && !canManage(actor, id, curRole) {
		s.fail(w, httpErr{status: http.StatusForbidden, code: "forbidden", msg: "You do not have permission to change this person."})
		return
	}
	newRole, newActive, newName := curRole, curActive, curName
	if in.Role != nil {
		if *in.Role != curRole && !canGrant(actor, *in.Role) {
			s.fail(w, httpErr{status: http.StatusForbidden, code: "forbidden", msg: "You cannot give someone that role.", fields: map[string]string{"role": "You cannot grant this role."}})
			return
		}
		newRole = *in.Role
	}
	if in.IsActive != nil {
		newActive = *in.IsActive
	}
	if in.FullName != nil {
		newName = strings.TrimSpace(*in.FullName)
	}
	if curRole == "owner" && curActive && (newRole != "owner" || !newActive) {
		var owners int
		if err := tx.QueryRowContext(ctx, `select count(*) from profiles where role = 'owner' and is_active`).Scan(&owners); err != nil {
			s.fail(w, err)
			return
		}
		if owners <= 1 {
			s.fail(w, httpErr{status: http.StatusConflict, code: "last_owner", msg: "There must always be at least one active owner. Make someone else an owner first."})
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `update profiles set role=$2::admin_role, is_active=$3, full_name=$4 where id=$1`, id, newRole, newActive, newName); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(ctx, tx, actor.ID, "team.member_updated", "team", id, map[string]any{
		"from": map[string]any{"role": curRole, "isActive": curActive}, "to": map[string]any{"role": newRole, "isActive": newActive}}); err != nil {
		s.fail(w, err)
		return
	}
	m, err := scanMember(tx.QueryRowContext(ctx, `select `+memberCols+` from profiles p left join auth.users u on u.id = p.id where p.id = $1`, id))
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: m})
}
