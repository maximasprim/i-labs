package admin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/auth"
)

func newAuthUser(t *testing.T, e *env, key string) string {
	t.Helper()
	var id string
	if err := e.db.QueryRow(`insert into auth.users (email) values ($1) returning id`, "zz-"+key+"@test.local").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTeamAccess(t *testing.T) {
	e := setup(t)
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "inactive": 403, "admin": 200, "owner": 200} {
		if c, _, _ := e.do("GET", "/team", who, nil); c != want {
			t.Errorf("%q list: want %d got %d", who, want, c)
		}
	}
	for _, who := range []string{"editor", "salesa", "client"} {
		if c, _, _ := e.do("POST", "/team", who, map[string]any{"email": "x@y.co", "fullName": "Xx Yy", "role": "sales"}); c != 403 {
			t.Errorf("%s add: want 403 got %d", who, c)
		}
		if c, _, _ := e.do("PATCH", "/team/"+e.ids["salesb"], who, map[string]any{"isActive": false}); c != 403 {
			t.Errorf("%s update: want 403 got %d", who, c)
		}
	}
}

func TestTeamListShowsEveryoneWithTheirEmailAndRole(t *testing.T) {
	e := setup(t)
	_, m, _ := e.do("GET", "/team", "owner", nil)
	byName := map[string]map[string]any{}
	for _, x := range list(m) {
		mm := x.(map[string]any)
		byName[mm["fullName"].(string)] = mm
	}
	if byName["ZZ owner"]["email"] != "zz-owner@test.local" || byName["ZZ owner"]["role"] != "owner" || byName["ZZ inactive"]["isActive"] != false || byName["ZZ salesa"]["role"] != "sales" {
		t.Errorf("team list wrong: %v", byName)
	}
	if _, found := byName["ZZ client"]; found {
		t.Error("an account without staff access is not a team member")
	}
}

func TestAddingMembers(t *testing.T) {
	e := setup(t)
	add := func(who string, body map[string]any) (int, map[string]any) {
		c, m, _ := e.do("POST", "/team", who, body)
		return c, m
	}
	// owner adds the signed-in-but-not-staff account as an editor
	c, m := add("owner", map[string]any{"email": "ZZ-Client@test.local", "fullName": "  ZZ New Editor ", "role": "editor"})
	d := data(m)
	if c != 201 || d["role"] != "editor" || d["isActive"] != true || d["fullName"] != "ZZ New Editor" || d["email"] != "zz-client@test.local" {
		t.Fatalf("add: %d %v", c, m)
	}
	if c, _, _ := e.do("GET", "/articles", "client", nil); c != 200 {
		t.Errorf("the new editor should have access straight away: %d", c)
	}
	if c, m := add("owner", map[string]any{"email": "zz-client@test.local", "fullName": "ZZ Again", "role": "sales"}); c != 409 || m["error"].(map[string]any)["code"] != "already_member" {
		t.Errorf("duplicate: %d %v", c, m)
	}
	if c, m := add("owner", map[string]any{"email": "nobody-here@test.local", "fullName": "ZZ Ghost", "role": "sales"}); c != 422 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "Invite them in Supabase") {
		t.Errorf("unknown email: %d %v", c, m)
	}
	for name, body := range map[string]map[string]any{"bad email": {"email": "nope", "fullName": "ZZ Name", "role": "sales"}, "short name": {"email": "a@b.co", "fullName": "Z", "role": "sales"}, "bad role": {"email": "a@b.co", "fullName": "ZZ Name", "role": "superuser"}} {
		if c, _ := add("owner", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("POST", "/team", "owner", map[string]any{"email": "a@b.co", "fullName": "ZZ Name", "role": "sales", "isActive": false}); c != 400 {
		t.Errorf("unknown field: %d", c)
	}

	// admins can add editors and sales, but cannot hand out admin or owner
	newAuthUser(t, e, "n1")
	newAuthUser(t, e, "n2")
	newAuthUser(t, e, "n3")
	if c, _ := add("admin", map[string]any{"email": "zz-n1@test.local", "fullName": "ZZ N One", "role": "sales"}); c != 201 {
		t.Errorf("admin adds sales: %d", c)
	}
	for _, role := range []string{"admin", "owner"} {
		if c, _ := add("admin", map[string]any{"email": "zz-n2@test.local", "fullName": "ZZ N Two", "role": role}); c != 403 {
			t.Errorf("admin must not grant %s: %d", role, c)
		}
	}
	if c, _ := add("owner", map[string]any{"email": "zz-n2@test.local", "fullName": "ZZ N Two", "role": "owner"}); c != 201 {
		t.Errorf("owner can add another owner: %d", c)
	}
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where action='team.member_added' and actor_id in ($1,$2)`, e.ids["owner"], e.ids["admin"]).Scan(&n)
	if n != 3 {
		t.Errorf("each addition must be audited, got %d", n)
	}
}

func TestWhoCanChangeWhom(t *testing.T) {
	e := setup(t)
	patch := func(who, target string, body map[string]any) (int, map[string]any) {
		c, m, _ := e.do("PATCH", "/team/"+e.ids[target], who, body)
		return c, m
	}
	// nobody changes their own access
	for who, body := range map[string]map[string]any{"owner": {"role": "sales"}, "admin": {"isActive": false}, "owner ": {"isActive": false}} {
		if c, m := patch(strings.TrimSpace(who), strings.TrimSpace(who), body); c != 409 || m["error"].(map[string]any)["code"] != "own_access" {
			t.Errorf("%s changing themselves: %d %v", who, c, m)
		}
	}
	if c, m := patch("salesa", "salesa", map[string]any{"fullName": "ZZ Renamed Self"}); c != 403 {
		t.Errorf("sales cannot reach the team API at all: %d %v", c, m)
	}
	if c, m := patch("admin", "admin", map[string]any{"fullName": "ZZ Admin Renamed"}); c != 200 || data(m)["fullName"] != "ZZ Admin Renamed" {
		t.Errorf("renaming yourself is fine: %d %v", c, m)
	}
	// admin manages editors and sales
	if c, m := patch("admin", "salesb", map[string]any{"role": "editor"}); c != 200 || data(m)["role"] != "editor" {
		t.Errorf("admin: sales -> editor: %d %v", c, m)
	}
	if c, _ := patch("admin", "salesb", map[string]any{"role": "admin"}); c != 403 {
		t.Errorf("admin must not promote to admin: %d", c)
	}
	if c, _ := patch("admin", "editor", map[string]any{"isActive": false}); c != 200 {
		t.Errorf("admin deactivates an editor: %d", c)
	}
	if c, _ := patch("admin", "owner", map[string]any{"isActive": false}); c != 403 {
		t.Errorf("admin must not touch an owner: %d", c)
	}
	if c, _ := patch("admin", "owner", map[string]any{"role": "sales"}); c != 403 {
		t.Errorf("admin must not demote an owner: %d", c)
	}
	// owner manages everyone
	if c, m := patch("owner", "admin", map[string]any{"role": "editor"}); c != 200 || data(m)["role"] != "editor" {
		t.Errorf("owner demotes an admin: %d %v", c, m)
	}
	if c, m := patch("owner", "salesa", map[string]any{"role": "owner"}); c != 200 || data(m)["role"] != "owner" {
		t.Errorf("owner promotes to owner: %d %v", c, m)
	}
	// validation
	for name, body := range map[string]map[string]any{"bad role": {"role": "boss"}, "empty": {}, "short name": {"fullName": "Z"}} {
		if c, _ := patch("owner", "editor", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _ := patch("owner", "editor", map[string]any{"isAdmin": true}); c != 400 {
		t.Errorf("unknown field: %d", c)
	}
	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		if c, _, _ := e.do("PATCH", "/team/"+id, "owner", map[string]any{"isActive": false}); c != 404 {
			t.Errorf("%s: want 404 got %d", id, c)
		}
	}
	var n int
	var detail string
	e.db.QueryRow(`select count(*), max(detail::text) from audit_logs where action='team.member_updated' and entity_id=$1`, e.ids["admin"]).Scan(&n, &detail)
	if n != 2 || !strings.Contains(detail, "editor") {
		t.Errorf("changes must be audited with before and after: %d %s", n, detail)
	}
}

func TestChangesTakeEffectImmediately(t *testing.T) {
	e := setup(t)
	if c, _, _ := e.do("GET", "/leads", "salesb", nil); c != 200 {
		t.Fatalf("precondition: %d", c)
	}
	e.do("PATCH", "/team/"+e.ids["salesb"], "owner", map[string]any{"isActive": false})
	if c, _, _ := e.do("GET", "/leads", "salesb", nil); c != 403 {
		t.Errorf("a deactivated member must lose access on their very next request: %d", c)
	}
	e.do("PATCH", "/team/"+e.ids["salesb"], "owner", map[string]any{"isActive": true, "role": "editor"})
	if c, _, _ := e.do("GET", "/leads", "salesb", nil); c != 403 {
		t.Errorf("an editor must not see leads: %d", c)
	}
	if c, _, _ := e.do("GET", "/articles", "salesb", nil); c != 200 {
		t.Errorf("the new role applies at once: %d", c)
	}
}

func TestTheBusinessCanNeverBeLeftWithoutAnOwner(t *testing.T) {
	e := setup(t)
	// A second owner, so two owners can try to remove each other at the same moment.
	if c, _, _ := e.do("PATCH", "/team/"+e.ids["salesa"], "owner", map[string]any{"role": "owner"}); c != 200 {
		t.Fatal("setup failed")
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[string]int{}
	for _, pair := range [][2]string{{"owner", "salesa"}, {"salesa", "owner"}} {
		wg.Add(1)
		go func(actor, target string) {
			defer wg.Done()
			c, _, _ := e.do("PATCH", "/team/"+e.ids[target], actor, map[string]any{"isActive": false})
			mu.Lock()
			codes[actor] = c
			mu.Unlock()
		}(pair[0], pair[1])
	}
	wg.Wait()
	var active int
	e.db.QueryRow(`select count(*) from profiles where role='owner' and is_active and id in ($1,$2)`, e.ids["owner"], e.ids["salesa"]).Scan(&active)
	ok := 0
	for _, c := range codes {
		if c == 200 {
			ok++
		}
	}
	if active < 1 || ok != 1 {
		t.Fatalf("two owners removing each other must leave exactly one: active owners=%d codes=%v", active, codes)
	}
	// and the safeguard is the rule itself, not just luck: the survivor cannot be removed by anyone who is not themselves
	var survivor string
	for k, v := range map[string]string{"owner": e.ids["owner"], "salesa": e.ids["salesa"]} {
		var a bool
		e.db.QueryRow(`select is_active from profiles where id=$1`, v).Scan(&a)
		if a {
			survivor = k
		}
	}
	if c, _, _ := e.do("PATCH", "/team/"+e.ids[survivor], survivor, map[string]any{"isActive": false}); c != 409 {
		t.Errorf("the last owner cannot deactivate themselves: %d", c)
	}
	_ = fmt.Sprint
}

// The safeguard must hold even for a request that was authenticated just before the other owner removed it.
func TestLastOwnerRuleHoldsForARequestAuthenticatedBeforeTheChange(t *testing.T) {
	e := setup(t)
	svc := Service{DB: e.db, Log: quiet()}
	r := chi.NewRouter()
	r.Route("/admin", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				// "a stale session": the member was an active owner when this request was authenticated
				next.ServeHTTP(w, req.WithContext(auth.WithUser(req.Context(), auth.User{ID: e.ids["salesa"], Name: "ZZ salesa", Role: "owner"})))
			})
		})
		svc.Routes(r)
	})
	// salesa was made an owner and then deactivated by the real owner a moment ago
	e.db.Exec(`update profiles set role='owner', is_active=false where id=$1`, e.ids["salesa"])
	body, _ := json.Marshal(map[string]any{"isActive": false})
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest("PATCH", "/admin/team/"+e.ids["owner"], bytes.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if rr.Code != 409 || out["error"].(map[string]any)["code"] != "last_owner" {
		t.Fatalf("removing the only active owner must be refused: %d %s", rr.Code, rr.Body.String())
	}
	var active bool
	e.db.QueryRow(`select is_active from profiles where id=$1`, e.ids["owner"]).Scan(&active)
	if !active {
		t.Error("the last owner must still be active")
	}
	// demoting is covered by the same rule
	body, _ = json.Marshal(map[string]any{"role": "sales"})
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest("PATCH", "/admin/team/"+e.ids["owner"], bytes.NewReader(body)))
	if rr.Code != 409 {
		t.Errorf("demoting the only active owner must be refused too: %d", rr.Code)
	}
}
