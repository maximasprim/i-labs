package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/primus-solutions/api/internal/email"
)

// ---- test helpers ----

type mailSink struct {
	mu   sync.Mutex
	sent []struct{ To, Subject, Text string }
}

func (m *mailSink) Send(_ context.Context, msg email.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, struct{ To, Subject, Text string }{msg.To, msg.Subject, msg.Text})
	return nil
}

// pdo calls the client portal API as one of the test people.
func (e *env) pdo(method, path, who string, body any) (int, map[string]any, []byte) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/portal"+path, rd)
	if tk := e.tokens[who]; tk != "" {
		req.Header.Set("Authorization", "Bearer "+tk)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out, rr.Body.Bytes()
}

func (e *env) sqlOne(q string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.db.QueryRow(q, args...).Scan(&s); err != nil {
		e.t.Fatalf("%v\n%s", err, q)
	}
	return s
}

// A portal world: organizations A (active), B (active), C (archived). People: ca1 member of A, ca2 approver of A, cb1 member of B,
// cout belongs to nothing, cdead has a deactivated account. Project A has one milestone that waits for approval, one that does not,
// a published update, a draft and one scheduled for later.
type world struct {
	orgA, orgB, orgC        string
	projA, projB            string
	msApprove, msPlain, msB string
}

func (e *env) world() world {
	e.t.Helper()
	w := world{}
	mkOrg := func(name, status string) string {
		return e.sqlOne(`insert into organizations (name, slug, status) values ($1,$2,$3::organization_status) returning id`, name, strings.ToLower(strings.ReplaceAll(name, " ", "-"))+"-"+status, status)
	}
	w.orgA, w.orgB, w.orgC = mkOrg("ZZ Org A", "active"), mkOrg("ZZ Org B", "active"), mkOrg("ZZ Org C", "archived")
	acct := func(key, name string, active bool) {
		e.db.Exec(`insert into client_accounts (id, full_name, is_active) values ($1,$2,$3)`, e.ids[key], name, active)
	}
	acct("ca1", "ZZ Ann Client", true)
	acct("ca2", "ZZ Approver Client", true)
	acct("cb1", "ZZ Beth Client", true)
	acct("cdead", "ZZ Dead Client", false)
	member := func(org, key, role string) {
		if _, err := e.db.Exec(`insert into organization_members (org_id, user_id, role) values ($1,$2,$3::client_role)`, org, e.ids[key], role); err != nil {
			e.t.Fatal(err)
		}
	}
	member(w.orgA, "ca1", "member")
	member(w.orgA, "ca2", "approver")
	member(w.orgB, "cb1", "member")
	member(w.orgA, "cdead", "member")
	w.projA = e.sqlOne(`insert into client_projects (org_id, name, summary, status, manager_id) values ($1,'ZZ Project A','Alpha','active',$2) returning id`, w.orgA, e.ids["pm"])
	w.projB = e.sqlOne(`insert into client_projects (org_id, name, status) values ($1,'ZZ Project B','active') returning id`, w.orgB)
	e.sqlOne(`insert into client_projects (org_id, name) values ($1,'ZZ Project C') returning id`, w.orgC)
	w.msApprove = e.sqlOne(`insert into project_milestones (project_id, title, requires_approval, status, sort_order) values ($1,'ZZ Design sign-off',true,'awaiting_approval',10) returning id`, w.projA)
	w.msPlain = e.sqlOne(`insert into project_milestones (project_id, title, status, sort_order) values ($1,'ZZ Build','in_progress',20) returning id`, w.projA)
	w.msB = e.sqlOne(`insert into project_milestones (project_id, title, requires_approval, status) values ($1,'ZZ B sign-off',true,'awaiting_approval') returning id`, w.projB)
	e.db.Exec(`insert into project_updates (project_id, title, body, published_at) values ($1,'ZZ Published','Visible', now() - interval '1 hour'), ($1,'ZZ Draft','SECRET DRAFT', null), ($1,'ZZ Scheduled','SECRET SCHEDULED', now() + interval '1 day')`, w.projA)
	return w
}

func ids(list []any) []string {
	out := []string{}
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m["id"].(string))
		}
	}
	return out
}

// ---- who may use the portal administration ----

func TestWhoMayRunClientPortalAdministration(t *testing.T) {
	e := setup(t)
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "inactive": 403, "cout": 403, "admin": 200, "owner": 200, "pm": 200} {
		if c, _, _ := e.do("GET", "/portal/organizations", who, nil); c != want {
			t.Errorf("GET organizations as %q: want %d got %d", who, want, c)
		}
		if c, _, _ := e.do("GET", "/portal/projects", who, nil); c != want {
			t.Errorf("GET projects as %q: want %d got %d", who, want, c)
		}
	}
	for _, who := range []string{"editor", "salesa", "client", "cout"} {
		if c, _, _ := e.do("POST", "/portal/organizations", who, map[string]any{"name": "ZZ Nope"}); c != 403 {
			t.Errorf("%s must not create organizations: %d", who, c)
		}
	}
	if e.count(`select count(*) from organizations where name = 'ZZ Nope'`) != 0 {
		t.Error("a refused request must not create anything")
	}
}

func TestProjectManagersSeeOnlyClientWork(t *testing.T) {
	e := setup(t)
	for path, want := range map[string]int{"/me": 200, "/dashboard": 200, "/leads": 403, "/articles": 403, "/services": 403, "/team": 403, "/scoring": 403, "/settings/company": 403, "/consultations": 403, "/media": 403, "/portal/organizations": 200} {
		if c, _, _ := e.do("GET", path, "pm", nil); c != want {
			t.Errorf("project manager GET %s: want %d got %d", path, want, c)
		}
	}
	// The dashboard they see holds no lead numbers.
	_, d, raw := e.do("GET", "/dashboard", "pm", nil)
	if strings.Contains(string(raw), "newInquiries") || strings.Contains(string(raw), "leadsByStatus") {
		t.Errorf("a project manager's dashboard must not carry lead statistics: %v", d)
	}
}

func TestTeamRulesForProjectManagers(t *testing.T) {
	e := setup(t)
	id := e.ids["ca1"]
	e.db.Exec(`insert into profiles (id, full_name, role, is_active) values ($1,'ZZ Promoted','editor',true)`, id)
	if c, m, _ := e.do("PATCH", "/team/"+id, "admin", map[string]any{"role": "project_manager"}); c != 200 || data(m)["role"] != "project_manager" {
		t.Fatalf("an admin may make someone a project manager: %d %v", c, m)
	}
	if c, _, _ := e.do("PATCH", "/team/"+id, "editor", map[string]any{"role": "editor"}); c != 403 {
		t.Errorf("an editor may not manage the team: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/team/"+id, "pm", map[string]any{"role": "admin"}); c != 403 {
		t.Errorf("a project manager may not manage the team: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/team/"+id, "admin", map[string]any{"role": "admin"}); c != 403 {
		t.Errorf("an admin may not grant admin: %d", c)
	}
	e.db.Exec(`delete from profiles where id = $1`, id)
}

// ---- organizations ----

func TestOrganizations(t *testing.T) {
	e := setup(t)
	c, m, _ := e.do("POST", "/portal/organizations", "pm", map[string]any{"name": "  ZZ  Acme   Clinics "})
	if c != 201 {
		t.Fatalf("create: %d %v", c, m)
	}
	a := data(m)
	if a["name"] != "ZZ Acme Clinics" || a["slug"] != "zz-acme-clinics" || a["status"] != "active" {
		t.Errorf("tidied name and generated address: %v", a)
	}
	_, m2, _ := e.do("POST", "/portal/organizations", "pm", map[string]any{"name": "ZZ Acme Clinics"})
	if data(m2)["slug"] == a["slug"] || data(m2)["slug"] != "zz-acme-clinics-2" {
		t.Errorf("a second organization with the same name gets its own address: %v", data(m2)["slug"])
	}
	for name, body := range map[string]map[string]any{"empty": {"name": " "}, "too long": {"name": strings.Repeat("a", 121)}, "control": {"name": "ZZ a\x00b"}} {
		if c, _, _ := e.do("POST", "/portal/organizations", "admin", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("POST", "/portal/organizations", "admin", map[string]any{"name": "ZZ x", "surprise": 1}); c != 400 {
		t.Errorf("unknown fields are refused: %d", c)
	}
	id := a["id"].(string)
	if c, m, _ := e.do("PATCH", "/portal/organizations/"+id, "owner", map[string]any{"name": "ZZ Acme Renamed"}); c != 200 || data(m)["name"] != "ZZ Acme Renamed" {
		t.Errorf("rename: %d %v", c, m)
	}
	if c, _, _ := e.do("PATCH", "/portal/organizations/"+id, "owner", map[string]any{"status": "deleted"}); c != 422 {
		t.Errorf("bad status: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/organizations/"+id, "owner", map[string]any{}); c != 422 {
		t.Errorf("empty patch: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/organizations/00000000-0000-0000-0000-000000000000", "owner", map[string]any{"name": "ZZ x"}); c != 404 {
		t.Errorf("unknown id: %d", c)
	}
	for _, bad := range []string{"nope", "123", url.PathEscape("' or 1=1 --")} {
		if c, _, _ := e.do("GET", "/portal/organizations/"+bad, "owner", nil); c != 404 {
			t.Errorf("malformed id %q: want 404 got %d", bad, c)
		}
	}
	// search treats % literally; filter by status; pagination reports a total
	if _, m, _ := e.do("GET", "/portal/organizations?q=%25", "pm", nil); len(list(m)) != 0 {
		t.Errorf("a percent sign in a search is literal, not a wildcard: %v", list(m))
	}
	e.do("PATCH", "/portal/organizations/"+id, "owner", map[string]any{"status": "archived"})
	if _, m, _ := e.do("GET", "/portal/organizations?status=archived&q=zz+acme", "pm", nil); len(list(m)) != 1 {
		t.Errorf("filter by status and name: %v", m)
	}
	if _, m, _ := e.do("GET", "/portal/organizations?q=zz&pageSize=1&page=2", "pm", nil); len(list(m)) != 1 || m["meta"].(map[string]any)["total"].(float64) < 2 {
		t.Errorf("pagination: %v", m)
	}
}

// ---- invitations and joining ----

func inviteToken(t *testing.T, m map[string]any) string {
	t.Helper()
	u := data(m)["acceptUrl"].(string)
	i := strings.Index(u, "token=")
	if i < 0 {
		t.Fatalf("no token in %q", u)
	}
	return u[i+len("token="):]
}

func TestInvitingAndJoining(t *testing.T) {
	e := setup(t)
	w := e.world()
	sent := func() int { e.mail.mu.Lock(); defer e.mail.mu.Unlock(); return len(e.mail.sent) }

	c, m, _ := e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "  ZZ-CNew@Test.Local ", "role": "approver"})
	if c != 201 {
		t.Fatalf("invite: %d %v", c, m)
	}
	token := inviteToken(t, m)
	d := data(m)
	if !strings.HasPrefix(d["acceptUrl"].(string), "https://site.test/portal/accept?token=") || d["emailed"] != true {
		t.Errorf("link and email: %v", d)
	}
	inv := d["invitation"].(map[string]any)
	if inv["email"] != "zz-cnew@test.local" || inv["role"] != "approver" {
		t.Errorf("address lower-cased and role kept: %v", inv)
	}
	e.mail.mu.Lock()
	last := e.mail.sent[len(e.mail.sent)-1]
	e.mail.mu.Unlock()
	if last.To != "zz-cnew@test.local" || !strings.Contains(last.Text, token) || !strings.Contains(last.Text, "ZZ Org A") {
		t.Errorf("the invitation email carries the link: %+v", last)
	}
	// The secret itself is never stored, only its hash.
	if e.count(`select count(*) from client_invitations where token_hash = '`+token+`'`) != 0 {
		t.Error("the raw secret must not be stored")
	}
	if got := e.sqlOne(`select length(token_hash)::text from client_invitations where email = 'zz-cnew@test.local'`); got != "64" {
		t.Errorf("a SHA-256 hash is stored: length %s", got)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.invitation_sent' and detail::text like '%zz-cnew%'`) != 0 {
		t.Error("the audit trail must not hold the email address")
	}

	// Rules for sending
	for name, body := range map[string]map[string]any{"bad email": {"email": "nope", "role": "member"}, "two emails": {"email": "a@b.co, c@d.co", "role": "member"}, "bad role": {"email": "x@y.co", "role": "owner"}} {
		if c, _, _ := e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-cnew@test.local", "role": "member"}); c != 409 {
		t.Errorf("a second open invitation to the same address: %d", c)
	}
	if c, _, _ := e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-ca1@test.local", "role": "member"}); c != 409 {
		t.Errorf("someone who already has access: %d", c)
	}
	if c, _, _ := e.do("POST", "/portal/organizations/"+w.orgC+"/invitations", "pm", map[string]any{"email": "x@y.co", "role": "member"}); c != 409 {
		t.Errorf("an archived organization cannot invite: %d", c)
	}
	if c, _, _ := e.do("POST", "/portal/organizations/00000000-0000-0000-0000-000000000000/invitations", "pm", map[string]any{"email": "x@y.co", "role": "member"}); c != 404 {
		t.Errorf("unknown organization: %d", c)
	}
	_, org, _ := e.do("GET", "/portal/organizations/"+w.orgA, "pm", nil)
	if n := len(data(org)["invitations"].([]any)); n != 1 {
		t.Errorf("one open invitation listed: %d", n)
	}
	if strings.Contains(string(mustJSON(org)), token) {
		t.Error("the organization view must never contain the invitation secret")
	}

	// Accepting
	body := func(tok, name string) map[string]any { return map[string]any{"token": tok, "fullName": name} }
	if c, _, _ := e.pdo("POST", "/invitations/accept", "", body(token, "New Person")); c != 401 {
		t.Errorf("accepting needs a signed-in account: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cother", body(token, "Wrong Person")); c != 403 {
		t.Errorf("a different account cannot use the link, even with the secret: %d", c)
	}
	e.db.Exec(`update auth.users set email_confirmed_at = null where id = $1`, e.ids["cnew"])
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cnew", body(token, "New Person")); c != 403 {
		t.Errorf("an unconfirmed email cannot accept: %d", c)
	}
	e.db.Exec(`update auth.users set email_confirmed_at = now() where id = $1`, e.ids["cnew"])
	if e.count(`select count(*) from organization_members where user_id = '`+e.ids["cnew"]+`'`) != 0 {
		t.Fatal("refused attempts must create nothing")
	}
	for name, tok := range map[string]string{"garbage": "x", "wrong but plausible": strings.Repeat("A", 43), "empty": ""} {
		if c, _, _ := e.pdo("POST", "/invitations/accept", "cnew", body(tok, "New Person")); c != 410 {
			t.Errorf("%s token: want 410 got %d", name, c)
		}
	}
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cnew", body(token, "  ")); c != 422 {
		t.Errorf("a name is required: %d", c)
	}
	if c, m, _ := e.pdo("POST", "/invitations/accept", "cnew", body(token, "New Person")); c != 200 || data(m)["role"] != "approver" || data(m)["organizationName"] != "ZZ Org A" {
		t.Fatalf("accept: %d %v", c, m)
	}
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cnew", body(token, "New Person")); c != 410 {
		t.Errorf("a link works once: %d", c)
	}
	if c, m, _ := e.pdo("GET", "/me", "cnew", nil); c != 200 || data(m)["name"] != "New Person" {
		t.Errorf("now a member: %d %v", c, m)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.invitation_accepted' and client_actor_id = '`+e.ids["cnew"]+`' and actor_id is null`) != 1 {
		t.Error("accepting is audited against the client, not a staff member")
	}
	if sent() < 1 {
		t.Error("an email was sent")
	}

	// Revoking, expiry, archived organizations
	c, m, _ = e.do("POST", "/portal/organizations/"+w.orgB+"/invitations", "pm", map[string]any{"email": "zz-cother@test.local", "role": "member"})
	if c != 201 {
		t.Fatalf("second invitation: %d %v", c, m)
	}
	tok2 := inviteToken(t, m)
	invID := data(m)["invitation"].(map[string]any)["id"].(string)
	if c, _, _ := e.do("DELETE", "/portal/invitations/"+invID, "pm", nil); c != 204 {
		t.Errorf("revoke: %d", c)
	}
	if c, _, _ := e.do("DELETE", "/portal/invitations/"+invID, "pm", nil); c != 404 {
		t.Errorf("revoking twice: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cother", body(tok2, "Other")); c != 410 {
		t.Errorf("a withdrawn invitation cannot be used: %d", c)
	}
	_, m, _ = e.do("POST", "/portal/organizations/"+w.orgB+"/invitations", "pm", map[string]any{"email": "zz-cother@test.local", "role": "member"})
	tok3 := inviteToken(t, m)
	e.db.Exec(`update client_invitations set expires_at = now() - interval '1 minute' where email = 'zz-cother@test.local' and accepted_at is null and revoked_at is null`)
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cother", body(tok3, "Other")); c != 410 {
		t.Errorf("an expired invitation cannot be used: %d", c)
	}
	if c, m, _ := e.do("POST", "/portal/organizations/"+w.orgB+"/invitations", "pm", map[string]any{"email": "zz-cother@test.local", "role": "member"}); c != 201 {
		t.Errorf("an expired invitation does not block a new one: %d %v", c, m)
	} else {
		tok4 := inviteToken(t, m)
		e.do("PATCH", "/portal/organizations/"+w.orgB, "pm", map[string]any{"status": "archived"})
		if c, _, _ := e.pdo("POST", "/invitations/accept", "cother", body(tok4, "Other")); c != 410 {
			t.Errorf("an invitation to an archived organization cannot be used: %d", c)
		}
	}
	// A deactivated account cannot rejoin by invitation, and nothing is created by the attempt.
	e.do("PATCH", "/portal/organizations/"+w.orgA, "pm", map[string]any{"status": "active"})
	e.db.Exec(`update organization_members set is_active = false where user_id = $1`, e.ids["cdead"])
	c, m, _ = e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-cdead@test.local", "role": "member"})
	if c != 201 {
		t.Fatalf("invite for the deactivated person: %d %v", c, m)
	}
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cdead", body(inviteToken(t, m), "Dead")); c != 403 {
		t.Errorf("a deactivated account cannot join: %d", c)
	}
	if e.count(`select count(*) from organization_members where user_id = '`+e.ids["cdead"]+`' and is_active`) != 0 {
		t.Error("the refused attempt must not reactivate access")
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestManagingMembers(t *testing.T) {
	e := setup(t)
	w := e.world()
	_, org, _ := e.do("GET", "/portal/organizations/"+w.orgA, "pm", nil)
	var ann, appr string
	for _, x := range data(org)["members"].([]any) {
		mm := x.(map[string]any)
		switch mm["fullName"] {
		case "ZZ Ann Client":
			ann = mm["id"].(string)
		case "ZZ Approver Client":
			appr = mm["id"].(string)
		}
	}
	if ann == "" || appr == "" {
		t.Fatalf("members listed with names: %v", org)
	}
	if c, _, _ := e.pdo("GET", "/projects", "ca1", nil); c != 200 {
		t.Fatal("setup: a member can use the portal")
	}
	if c, m, _ := e.do("PATCH", "/portal/members/"+ann, "pm", map[string]any{"role": "approver"}); c != 200 || data(m)["role"] != "approver" {
		t.Errorf("promote: %d %v", c, m)
	}
	// Removing access takes effect on the very next request.
	if c, m, _ := e.do("PATCH", "/portal/members/"+ann, "pm", map[string]any{"isActive": false}); c != 200 || data(m)["isActive"] != false {
		t.Errorf("remove: %d %v", c, m)
	}
	if c, m, _ := e.pdo("GET", "/projects", "ca1", nil); c != 403 || m["error"].(map[string]any)["code"] != "no_organization" {
		t.Errorf("a removed member is locked out at once: %d %v", c, m)
	}
	if c, _, _ := e.pdo("GET", "/projects/"+w.projA, "ca1", nil); c != 403 {
		t.Errorf("and cannot open a project directly: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/members/"+ann, "pm", map[string]any{"isActive": true}); c != 200 {
		t.Errorf("restore: %d", c)
	}
	if c, _, _ := e.pdo("GET", "/projects", "ca1", nil); c != 200 {
		t.Errorf("restored access works again: %d", c)
	}
	for name, body := range map[string]map[string]any{"bad role": {"role": "owner"}, "empty": {}} {
		if c, _, _ := e.do("PATCH", "/portal/members/"+appr, "pm", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("PATCH", "/portal/members/00000000-0000-0000-0000-000000000000", "pm", map[string]any{"isActive": false}); c != 404 {
		t.Errorf("unknown member: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/members/"+appr, "editor", map[string]any{"isActive": false}); c != 403 {
		t.Errorf("only portal staff: %d", c)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.member_changed'`) != 3 {
		t.Errorf("each change is audited")
	}
}

func TestStaffAccountsCannotJoinAsClients(t *testing.T) {
	e := setup(t)
	w := e.world()
	// An invitation that happens to be sent to a staff member's own email address.
	c, m, _ := e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-editor@test.local", "role": "member"})
	if c != 201 {
		t.Fatalf("invite: %d %v", c, m)
	}
	if c, m, _ := e.pdo("POST", "/invitations/accept", "editor", map[string]any{"token": inviteToken(t, m), "fullName": "Edi Tor"}); c != 403 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "staff account") {
		t.Errorf("a staff account cannot become a client: %d %v", c, m)
	}
	if e.count(`select count(*) from client_accounts where id = '`+e.ids["editor"]+`'`) != 0 || e.count(`select count(*) from organization_members where user_id = '`+e.ids["editor"]+`'`) != 0 {
		t.Error("the refused attempt must create nothing, so one sign-in never holds both kinds of access")
	}
	// And the invitation was not used up by the refused attempt.
	if e.count(`select count(*) from client_invitations where email = 'zz-editor@test.local' and accepted_at is null and revoked_at is null`) != 1 {
		t.Error("the invitation stays open")
	}
}

func TestPreviewingAnInvitation(t *testing.T) {
	e := setup(t)
	w := e.world()
	prev := func(tok string) (int, map[string]any, []byte) {
		return e.pdo("POST", "/invitations/preview", "", map[string]any{"token": tok})
	}

	c, m, _ := e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-cnew@test.local", "role": "approver"})
	if c != 201 {
		t.Fatal(c, m)
	}
	tok := inviteToken(t, m)
	if c, m, raw := prev(tok); c != 200 || data(m)["organizationName"] != "ZZ Org A" || data(m)["role"] != "approver" || data(m)["email"] != "zz-cnew@test.local" || strings.Contains(string(raw), "token") {
		t.Errorf("a holder of the secret learns who is inviting them, for which address: %d %s", c, raw)
	}
	// Every kind of invalid invitation gets the same answer, so nothing can be learned by guessing.
	_, _, unknown := prev(strings.Repeat("A", 43))
	_, _, short := prev("x")
	var bodies [][]byte
	bodies = append(bodies, unknown, short)
	// withdrawn
	inv := data(m)["invitation"].(map[string]any)["id"].(string)
	e.do("DELETE", "/portal/invitations/"+inv, "pm", nil)
	c1, _, withdrawn := prev(tok)
	bodies = append(bodies, withdrawn)
	// expired
	c, m, _ = e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-cnew@test.local", "role": "member"})
	tok2 := inviteToken(t, m)
	e.db.Exec(`update client_invitations set expires_at = now() - interval '1 minute' where email = 'zz-cnew@test.local' and accepted_at is null and revoked_at is null`)
	c2, _, expired := prev(tok2)
	bodies = append(bodies, expired)
	// used
	c, m, _ = e.do("POST", "/portal/organizations/"+w.orgA+"/invitations", "pm", map[string]any{"email": "zz-cnew@test.local", "role": "member"})
	tok3 := inviteToken(t, m)
	if c, _, _ := e.pdo("POST", "/invitations/accept", "cnew", map[string]any{"token": tok3, "fullName": "New"}); c != 200 {
		t.Fatalf("accept: %d", c)
	}
	c3, _, used := prev(tok3)
	bodies = append(bodies, used)
	// archived organization
	c, m, _ = e.do("POST", "/portal/organizations/"+w.orgB+"/invitations", "pm", map[string]any{"email": "zz-cother@test.local", "role": "member"})
	tok4 := inviteToken(t, m)
	e.do("PATCH", "/portal/organizations/"+w.orgB, "pm", map[string]any{"status": "archived"})
	c4, _, archived := prev(tok4)
	bodies = append(bodies, archived)
	for i, st := range []int{c1, c2, c3, c4} {
		if st != 410 {
			t.Errorf("case %d: want 410 got %d", i, st)
		}
	}
	for i, b := range bodies {
		if !bytes.Equal(b, bodies[0]) {
			t.Errorf("invalid invitation #%d answers differently from the others:\n%s\n%s", i, b, bodies[0])
		}
	}
	if c, _, _ := e.pdo("POST", "/invitations/preview", "", map[string]any{"token": tok, "surprise": 1}); c != 400 {
		t.Errorf("unknown fields: %d", c)
	}
}

func TestWhoCanBeAProjectManager(t *testing.T) {
	e := setup(t)
	c, m, _ := e.do("GET", "/portal/managers", "pm", nil)
	if c != 200 {
		t.Fatalf("%d %v", c, m)
	}
	got := map[string]string{}
	for _, x := range list(m) {
		mm := x.(map[string]any)
		got[mm["id"].(string)] = mm["role"].(string)
	}
	for who, role := range map[string]string{"owner": "owner", "admin": "admin", "pm": "project_manager"} {
		if got[e.ids[who]] != role {
			t.Errorf("%s (%s) should be offered: %v", who, role, got)
		}
	}
	for _, who := range []string{"editor", "salesa", "inactive", "client"} {
		if _, in := got[e.ids[who]]; in {
			t.Errorf("%s must not be offered as a project manager", who)
		}
	}
	for who, want := range map[string]int{"": 401, "editor": 403, "salesa": 403, "client": 403, "owner": 200, "admin": 200} {
		if c, _, _ := e.do("GET", "/portal/managers", who, nil); c != want {
			t.Errorf("GET managers as %q: want %d got %d", who, want, c)
		}
	}
}
