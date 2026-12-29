package admin

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

// ---- tenant isolation: the tests that matter most ----

func TestAClientSeesOnlyTheirOwnOrganization(t *testing.T) {
	e := setup(t)
	w := e.world()

	_, m, _ := e.pdo("GET", "/projects", "ca1", nil)
	got := ids(list(m))
	if len(got) != 1 || got[0] != w.projA {
		t.Fatalf("a member of A sees exactly project A: %v", got)
	}
	_, m, _ = e.pdo("GET", "/projects", "cb1", nil)
	if got := ids(list(m)); len(got) != 1 || got[0] != w.projB {
		t.Fatalf("a member of B sees exactly project B: %v", got)
	}

	// Another organization's project is "not found", byte for byte the same answer as a project that does not exist.
	cB, _, rawB := e.pdo("GET", "/projects/"+w.projB, "ca1", nil)
	cX, _, rawX := e.pdo("GET", "/projects/00000000-0000-0000-0000-000000000000", "ca1", nil)
	if cB != 404 || cX != 404 || !bytes.Equal(rawB, rawX) {
		t.Errorf("someone else's project must look exactly like a missing one: %d %s / %d %s", cB, rawB, cX, rawX)
	}
	if c, _, _ := e.pdo("GET", "/projects/not-a-uuid", "ca1", nil); c != 404 {
		t.Errorf("a malformed id: %d", c)
	}
	// An archived organization's project is invisible to its own members.
	var projC string
	e.db.QueryRow(`select id from client_projects where name = 'ZZ Project C'`).Scan(&projC)
	e.db.Exec(`insert into client_accounts (id, full_name) values ($1,'ZZ C')`, e.ids["cother"])
	e.db.Exec(`insert into organization_members (org_id, user_id) values ($1,$2)`, w.orgC, e.ids["cother"])
	if c, _, _ := e.pdo("GET", "/projects", "cother", nil); c != 403 {
		t.Errorf("a member of only an archived organization has no portal: %d", c)
	}
	if c, _, _ := e.pdo("GET", "/projects/"+projC, "cother", nil); c != 403 {
		t.Errorf("and cannot open its project: %d", c)
	}

	// People who belong to nothing, and deactivated accounts.
	for _, who := range []string{"cout", "cdead", "client"} {
		for _, path := range []string{"/me", "/projects", "/projects/" + w.projA} {
			if c, m, _ := e.pdo("GET", path, who, nil); c != 403 || m["error"].(map[string]any)["code"] != "no_organization" {
				t.Errorf("%s GET %s: want 403 no_organization, got %d %v", who, path, c, m)
			}
		}
	}
	// Not signed in, or a staff token: the portal is for clients.
	for _, who := range []string{"", "pm", "owner", "admin", "salesa"} {
		want := 403
		if who == "" {
			want = 401
		}
		if c, _, _ := e.pdo("GET", "/projects", who, nil); c != want {
			t.Errorf("%q on the portal: want %d got %d", who, want, c)
		}
	}
	// And a client token opens nothing in the staff API.
	for _, path := range []string{"/portal/organizations", "/portal/projects", "/leads", "/me", "/team"} {
		if c, _, _ := e.do("GET", path, "ca1", nil); c != 403 {
			t.Errorf("a client token on the staff API %s: %d", path, c)
		}
	}
}

func TestWhatAClientIsShownOfAProject(t *testing.T) {
	e := setup(t)
	w := e.world()
	c, m, raw := e.pdo("GET", "/projects/"+w.projA, "ca1", nil)
	if c != 200 {
		t.Fatalf("%d %s", c, raw)
	}
	d := data(m)
	if d["name"] != "ZZ Project A" || d["organizationName"] != "ZZ Org A" || d["yourRole"] != "member" {
		t.Errorf("project and role: %v", d)
	}
	ups := d["updates"].([]any)
	if len(ups) != 1 || ups[0].(map[string]any)["title"] != "ZZ Published" {
		t.Errorf("only the published update is shown: %v", ups)
	}
	for _, secret := range []string{"SECRET DRAFT", "SECRET SCHEDULED", "ZZ Draft", "ZZ Scheduled"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("a draft or scheduled update leaked to a client: %q", secret)
		}
	}
	if strings.Contains(string(raw), e.ids["pm"]) || strings.Contains(string(raw), "managerId") {
		t.Errorf("staff identifiers must not be shown to clients: %s", raw)
	}
	if d["managerName"] != "ZZ pm" {
		t.Errorf("the project manager's name is shown (so the client knows who to ask): %v", d["managerName"])
	}
	ms := d["milestones"].([]any)
	if len(ms) != 2 || ms[0].(map[string]any)["title"] != "ZZ Design sign-off" {
		t.Errorf("milestones in order: %v", ms)
	}
	if can := ms[0].(map[string]any)["canApprove"]; can != false {
		t.Errorf("a plain member cannot approve: %v", can)
	}
	// An approver of the same organization can.
	_, m, _ = e.pdo("GET", "/projects/"+w.projA, "ca2", nil)
	ms = data(m)["milestones"].([]any)
	if ms[0].(map[string]any)["canApprove"] != true || ms[1].(map[string]any)["canApprove"] != false {
		t.Errorf("the approver may approve the milestone that is waiting, not the other: %v", ms)
	}
	// Staff see the drafts; clients never do.
	_, sm, sraw := e.do("GET", "/portal/projects/"+w.projA, "pm", nil)
	if len(data(sm)["updates"].([]any)) != 3 || !strings.Contains(string(sraw), "SECRET DRAFT") {
		t.Errorf("staff see all three updates: %v", data(sm)["updates"])
	}
	// The list view also hides staff identifiers.
	_, _, lraw := e.pdo("GET", "/projects", "ca1", nil)
	if strings.Contains(string(lraw), e.ids["pm"]) {
		t.Error("project list leaks a staff id")
	}
}

func TestApprovingMilestones(t *testing.T) {
	e := setup(t)
	w := e.world()
	path := "/milestones/" + w.msApprove + "/approve"

	// Who may not
	if c, _, _ := e.pdo("POST", path, "", map[string]any{}); c != 401 {
		t.Errorf("not signed in: %d", c)
	}
	if c, m, _ := e.pdo("POST", path, "ca1", map[string]any{"comment": "Looks good"}); c != 403 {
		t.Errorf("a plain member cannot approve: %d %v", c, m)
	}
	if c, _, raw := e.pdo("POST", "/milestones/"+w.msB+"/approve", "ca2", map[string]any{}); c != 404 {
		t.Errorf("an approver in A cannot approve B's milestone, and learns nothing about it: %d %s", c, raw)
	}
	_, _, rawOther := e.pdo("POST", "/milestones/"+w.msB+"/approve", "ca2", map[string]any{})
	_, _, rawMissing := e.pdo("POST", "/milestones/00000000-0000-0000-0000-000000000000/approve", "ca2", map[string]any{})
	if !bytes.Equal(rawOther, rawMissing) {
		t.Errorf("another organization's milestone looks exactly like a missing one:\n%s\n%s", rawOther, rawMissing)
	}
	if c, _, _ := e.pdo("POST", path, "cout", map[string]any{}); c != 403 {
		t.Errorf("a person with no organization: %d", c)
	}
	if c, _, _ := e.pdo("POST", path, "ca2", map[string]any{"comment": strings.Repeat("x", 1001)}); c != 422 {
		t.Errorf("an over-long comment: %d", c)
	}
	if c, _, _ := e.pdo("POST", path, "ca2", map[string]any{"surprise": true}); c != 400 {
		t.Errorf("unknown fields: %d", c)
	}
	if got := e.sqlOne(`select status::text from project_milestones where id = $1`, w.msApprove); got != "awaiting_approval" {
		t.Fatalf("nothing changed by refused attempts: %s", got)
	}
	// A milestone that does not need approval
	if c, _, _ := e.pdo("POST", "/milestones/"+w.msPlain+"/approve", "ca2", map[string]any{}); c != 409 {
		t.Errorf("not an approval milestone: %d", c)
	}

	// The approval
	c, m, raw := e.pdo("POST", path, "ca2", map[string]any{"comment": "  Approved, thank you.  "})
	if c != 200 {
		t.Fatalf("approve: %d %s", c, raw)
	}
	d := data(m)
	if d["status"] != "approved" || d["approvedBy"] != "ZZ Approver Client" || d["approvalComment"] != "Approved, thank you." || d["approvedAt"] == nil {
		t.Errorf("recorded with who, when and the comment: %v", d)
	}
	if c, _, _ := e.pdo("POST", path, "ca2", map[string]any{}); c != 409 {
		t.Errorf("approving twice: %d", c)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.milestone_approved' and client_actor_id = '`+e.ids["ca2"]+`' and actor_id is null`) != 1 {
		t.Error("exactly one audit entry, attributed to the client")
	}
	var detail string
	e.db.QueryRow(`select detail::text from audit_logs where action = 'portal.milestone_approved'`).Scan(&detail)
	if strings.Contains(detail, "thank you") || strings.Contains(detail, "ZZ") {
		t.Errorf("the audit entry holds ids only, not comment text or names: %s", detail)
	}

	// Staff cannot undo or alter an approval, or delete the record of it.
	if c, _, _ := e.do("PATCH", "/portal/milestones/"+w.msApprove, "pm", map[string]any{"status": "upcoming"}); c != 409 {
		t.Errorf("an approved milestone is locked: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/milestones/"+w.msApprove, "pm", map[string]any{"title": "Renamed after approval"}); c != 409 {
		t.Errorf("even its title: %d", c)
	}
	if c, _, _ := e.do("DELETE", "/portal/milestones/"+w.msApprove, "pm", nil); c != 409 {
		t.Errorf("and it cannot be deleted: %d", c)
	}
	if got := e.sqlOne(`select title from project_milestones where id = $1`, w.msApprove); got != "ZZ Design sign-off" {
		t.Errorf("unchanged: %s", got)
	}
	// Once approved the client sees it as approved and can no longer approve it.
	_, m, _ = e.pdo("GET", "/projects/"+w.projA, "ca2", nil)
	first := data(m)["milestones"].([]any)[0].(map[string]any)
	if first["status"] != "approved" || first["canApprove"] != false {
		t.Errorf("%v", first)
	}
}

func TestApprovalWaitsForTheRightStatus(t *testing.T) {
	e := setup(t)
	w := e.world()
	e.db.Exec(`update project_milestones set status = 'in_progress' where id = $1`, w.msApprove)
	if c, _, _ := e.pdo("POST", "/milestones/"+w.msApprove+"/approve", "ca2", map[string]any{}); c != 409 {
		t.Errorf("a milestone that is not yet waiting cannot be approved early: %d", c)
	}
}

func TestRemovedAccessAlsoStopsApproving(t *testing.T) {
	e := setup(t)
	w := e.world()
	e.db.Exec(`update organization_members set is_active = false where user_id = $1`, e.ids["ca2"])
	if c, _, _ := e.pdo("POST", "/milestones/"+w.msApprove+"/approve", "ca2", map[string]any{}); c != 403 {
		t.Errorf("a removed approver is locked out: %d", c)
	}
	e.db.Exec(`update organization_members set is_active = true where user_id = $1`, e.ids["ca2"])
	e.db.Exec(`update client_accounts set is_active = false where id = $1`, e.ids["ca2"])
	if c, _, _ := e.pdo("POST", "/milestones/"+w.msApprove+"/approve", "ca2", map[string]any{}); c != 403 {
		t.Errorf("a deactivated account is locked out: %d", c)
	}
	e.db.Exec(`update client_accounts set is_active = true where id = $1`, e.ids["ca2"])
	e.db.Exec(`update organizations set status = 'archived' where id = $1`, w.orgA)
	if c, _, _ := e.pdo("POST", "/milestones/"+w.msApprove+"/approve", "ca2", map[string]any{}); c != 403 {
		t.Errorf("an archived organization approves nothing: %d", c)
	}
	if got := e.sqlOne(`select status::text from project_milestones where id = $1`, w.msApprove); got != "awaiting_approval" {
		t.Errorf("nothing was approved: %s", got)
	}
}

// Two approvers clicking at the same moment: exactly one approval is recorded.
func TestSimultaneousApprovalsRecordOnlyOne(t *testing.T) {
	e := setup(t)
	w := e.world()
	e.db.Exec(`insert into client_accounts (id, full_name) values ($1,'ZZ Second Approver')`, e.ids["cnew"])
	e.db.Exec(`insert into organization_members (org_id, user_id, role) values ($1,$2,'approver')`, w.orgA, e.ids["cnew"])
	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			who := "ca2"
			if i%2 == 1 {
				who = "cnew"
			}
			codes[i], _, _ = e.pdo("POST", "/milestones/"+w.msApprove+"/approve", who, map[string]any{})
		}(i)
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 409:
			conflict++
		default:
			t.Errorf("unexpected status %d in %v", c, codes)
		}
	}
	if ok != 1 || conflict != len(codes)-1 {
		t.Errorf("exactly one approval must win: %v", codes)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.milestone_approved'`) != 1 {
		t.Error("and exactly one audit entry")
	}
}

// ---- staff: projects, milestones, updates ----

func TestStaffManageProjectsMilestonesAndUpdates(t *testing.T) {
	e := setup(t)
	w := e.world()
	c, m, raw := e.do("POST", "/portal/projects", "pm", map[string]any{"organizationId": w.orgB, "name": "  ZZ  New   Build ", "summary": "Line one\nLine two", "startsOn": "2026-01-10", "targetDate": "2026-06-30", "managerId": e.ids["pm"]})
	if c != 201 {
		t.Fatalf("create project: %d %s", c, raw)
	}
	d := data(m)
	pid := d["id"].(string)
	if d["name"] != "ZZ New Build" || d["status"] != "planning" || d["managerName"] != "ZZ pm" || d["startsOn"] != "2026-01-10" || d["organizationName"] != "ZZ Org B" {
		t.Errorf("tidied, defaults and manager: %v", d)
	}
	for name, body := range map[string]map[string]any{
		"no name":           {"organizationId": w.orgB, "name": " "},
		"no organization":   {"name": "ZZ x"},
		"unknown org":       {"organizationId": "00000000-0000-0000-0000-000000000000", "name": "ZZ x"},
		"bad status":        {"organizationId": w.orgB, "name": "ZZ x", "status": "done"},
		"bad date":          {"organizationId": w.orgB, "name": "ZZ x", "startsOn": "31/12/2026"},
		"dates reversed":    {"organizationId": w.orgB, "name": "ZZ x", "startsOn": "2026-06-30", "targetDate": "2026-01-01"},
		"manager not staff": {"organizationId": w.orgB, "name": "ZZ x", "managerId": e.ids["ca1"]},
		"manager is editor": {"organizationId": w.orgB, "name": "ZZ x", "managerId": e.ids["editor"]},
		"long summary":      {"organizationId": w.orgB, "name": "ZZ x", "summary": strings.Repeat("a", 2001)},
	} {
		if c, _, _ := e.do("POST", "/portal/projects", "pm", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("POST", "/portal/projects", "pm", map[string]any{"organizationId": w.orgC, "name": "ZZ x"}); c != 409 {
		t.Errorf("an archived organization takes no new projects: %d", c)
	}
	if c, m, _ := e.do("PATCH", "/portal/projects/"+pid, "admin", map[string]any{"status": "active", "targetDate": ""}); c != 200 || data(m)["status"] != "active" || data(m)["targetDate"] != nil {
		t.Errorf("patch (and clearing a date): %d %v", c, m)
	}
	if c, _, _ := e.do("PATCH", "/portal/projects/"+pid, "pm", map[string]any{"targetDate": "2026-06-30"}); c != 200 {
		t.Errorf("setting a target date: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/projects/"+pid, "pm", map[string]any{"startsOn": "2027-01-01"}); c != 422 {
		t.Errorf("moving the start after the target is refused: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/projects/"+pid, "pm", map[string]any{"organizationId": w.orgA}); c != 400 {
		t.Errorf("a project cannot be moved to another organization: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/projects/"+pid, "pm", map[string]any{}); c != 422 {
		t.Errorf("empty patch: %d", c)
	}
	if _, m, _ := e.do("GET", "/portal/projects?organizationId="+w.orgB+"&status=active", "pm", nil); len(list(m)) != 2 { // the fixture's project B and this one
		t.Errorf("filter: %v", m)
	}
	if c, _, _ := e.do("GET", "/portal/projects?organizationId=nope", "pm", nil); c != 422 {
		t.Errorf("a malformed organization filter: %d", c)
	}

	// milestones
	c, m, _ = e.do("POST", "/portal/projects/"+pid+"/milestones", "pm", map[string]any{"title": "ZZ Kickoff", "requiresApproval": true, "dueOn": "2026-02-01"})
	if c != 201 {
		t.Fatalf("milestone: %d %v", c, m)
	}
	m1 := data(m)
	_, m, _ = e.do("POST", "/portal/projects/"+pid+"/milestones", "pm", map[string]any{"title": "ZZ Second"})
	if data(m)["sortOrder"].(float64) <= m1["sortOrder"].(float64) {
		t.Errorf("new milestones go to the end: %v then %v", m1["sortOrder"], data(m)["sortOrder"])
	}
	for name, body := range map[string]map[string]any{
		"no title":                       {"title": ""},
		"approved is not for staff":      {"title": "ZZ x", "requiresApproval": true, "status": "approved"},
		"awaiting without approval flag": {"title": "ZZ x", "status": "awaiting_approval"},
		"unknown status":                 {"title": "ZZ x", "status": "finished"},
		"bad date":                       {"title": "ZZ x", "dueOn": "tomorrow"},
	} {
		if c, _, _ := e.do("POST", "/portal/projects/"+pid+"/milestones", "pm", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("POST", "/portal/projects/00000000-0000-0000-0000-000000000000/milestones", "pm", map[string]any{"title": "ZZ x"}); c != 404 {
		t.Errorf("unknown project: %d", c)
	}
	mid := m1["id"].(string)
	if c, m, _ := e.do("PATCH", "/portal/milestones/"+mid, "pm", map[string]any{"status": "awaiting_approval"}); c != 200 || data(m)["status"] != "awaiting_approval" {
		t.Errorf("move to awaiting approval: %d %v", c, m)
	}
	if c, _, _ := e.do("PATCH", "/portal/milestones/"+mid, "pm", map[string]any{"requiresApproval": false}); c != 422 {
		t.Errorf("cannot stop needing approval while waiting for it: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/milestones/"+mid, "pm", map[string]any{"status": "approved"}); c != 422 {
		t.Errorf("staff cannot approve: %d", c)
	}
	// The client approves what staff put forward, then staff can no longer change it.
	if c, _, _ := e.pdo("POST", "/milestones/"+mid+"/approve", "cb1", map[string]any{}); c != 403 {
		t.Errorf("cb1 is a member, not an approver: %d", c)
	}
	if c, _, _ := e.do("DELETE", "/portal/milestones/"+data(m)["id"].(string), "pm", nil); c != 204 {
		t.Errorf("deleting an ordinary milestone: %d", c)
	}
	if c, _, _ := e.do("DELETE", "/portal/milestones/"+data(m)["id"].(string), "pm", nil); c != 404 {
		t.Errorf("deleting twice: %d", c)
	}

	// updates: draft, publish, take back
	c, m, _ = e.do("POST", "/portal/projects/"+pid+"/updates", "pm", map[string]any{"title": "ZZ Week 1", "body": "We started.\nGood progress."})
	if c != 201 || data(m)["publishedAt"] != nil {
		t.Fatalf("a new update is a draft by default: %d %v", c, m)
	}
	uid := data(m)["id"].(string)
	e.db.Exec(`insert into client_accounts (id, full_name) values ($1,'ZZ Bee')`, e.ids["cother"])
	e.db.Exec(`insert into organization_members (org_id, user_id) values ($1,$2)`, w.orgB, e.ids["cother"])
	visible := func() int {
		_, m, _ := e.pdo("GET", "/projects/"+pid, "cother", nil)
		return len(data(m)["updates"].([]any))
	}
	if visible() != 0 {
		t.Error("a draft is invisible to clients")
	}
	if c, m, _ := e.do("PATCH", "/portal/updates/"+uid, "pm", map[string]any{"publish": true}); c != 200 || data(m)["publishedAt"] == nil {
		t.Errorf("publish: %d %v", c, m)
	}
	if visible() != 1 {
		t.Error("a published update is visible to clients")
	}
	if c, m, _ := e.do("PATCH", "/portal/updates/"+uid, "pm", map[string]any{"publish": false, "title": "ZZ Week 1 (corrected)"}); c != 200 || data(m)["publishedAt"] != nil {
		t.Errorf("take back to draft: %d %v", c, m)
	}
	if visible() != 0 {
		t.Error("a retracted update disappears from clients at once")
	}
	for name, body := range map[string]map[string]any{"no title": {"title": " ", "body": "x"}, "no body": {"title": "x", "body": ""}, "huge": {"title": "x", "body": strings.Repeat("a", 5001)}} {
		if c, _, _ := e.do("POST", "/portal/projects/"+pid+"/updates", "pm", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("PATCH", "/portal/updates/"+uid, "pm", map[string]any{}); c != 422 {
		t.Errorf("empty patch: %d", c)
	}
	if c, _, _ := e.do("POST", "/portal/projects/00000000-0000-0000-0000-000000000000/updates", "pm", map[string]any{"title": "x", "body": "y"}); c != 404 {
		t.Errorf("unknown project: %d", c)
	}

	// audit: every staff change is recorded, with ids and statuses only
	var all string
	rows, _ := e.db.Query(`select detail::text from audit_logs where action like 'portal.%'`)
	for rows.Next() {
		var s string
		rows.Scan(&s)
		all += s
	}
	rows.Close()
	for _, leak := range []string{"ZZ", "Kickoff", "Week 1", "@", "We started"} {
		if strings.Contains(all, leak) {
			t.Errorf("audit details must hold ids and statuses only, found %q in %s", leak, all)
		}
	}
	if e.count(`select count(*) from audit_logs where action like 'portal.%' and actor_id = '`+e.ids["pm"]+`'`) < 8 {
		t.Error("the project manager's changes are audited against them")
	}
}
