package admin

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	_ "github.com/lib/pq"
	"github.com/primus-solutions/api/internal/assistant"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/consult"
	"github.com/primus-solutions/api/internal/media"
	"github.com/primus-solutions/api/internal/portal"
	"github.com/primus-solutions/api/internal/storage"
)

var testSecret = []byte("integration-secret-32-bytes-minimum!!")

type env struct {
	t      *testing.T
	db     *sql.DB
	h      http.Handler
	tokens map[string]string
	ids    map[string]string
	leads  map[string]string
	mem    *storage.Memory // the file storage used by the attachment routes
	files  *attachment.Service
	pics   *media.Service
	mail   *mailSink // every email the API sent
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func token(sub string) string {
	s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": sub, "aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(testSecret)
	return s
}

func cleanup(db *sql.DB) {
	for _, q := range []string{
		`delete from audit_logs where actor_id in (select id from auth.users where email like 'zz-%@test.local') or client_actor_id in (select id from auth.users where email like 'zz-%@test.local')`,
		`delete from audit_logs where action like 'portal.%'`,
		`delete from client_projects where org_id in (select id from organizations where name like 'ZZ %')`,
		`delete from organizations where name like 'ZZ %'`,
		`delete from audit_logs where entity in ('article','project','product') and detail::text like '%zz-%'`,
		`delete from project_inquiries where full_name like 'ZZ %' or email like 'zz-%@test.local'`,
		`delete from inquiry_attachments where display_name like 'zz-%'`,
		`delete from media where display_name like 'zz-%'`,
		`delete from consultation_requests where full_name like 'ZZ %'`,
		`delete from site_settings where key in ('lead_scoring','consultation_availability','company','notifications','lead_options')`,
		`delete from articles where slug like 'zz-%'`,
		`delete from projects where slug like 'zz-%'`,
		`delete from products where slug like 'zz-%'`,
		`delete from technologies where slug like 'zz-%'`,
		`delete from article_categories where slug like 'zz-%'`,
		`delete from article_tags where slug like 'zz-%'`,
		`delete from authors where slug like 'zz-%' or profile_id in (select id from auth.users where email like 'zz-%@test.local')`,
		`delete from profiles where id in (select id from auth.users where email like 'zz-%@test.local')`,
		`delete from auth.users where email like 'zz-%@test.local'`,
	} {
		if _, err := db.Exec(q); err != nil {
			panic(err.Error() + "\n" + q)
		}
	}
}

func setup(t *testing.T) *env { return setupWith(t, nil) }

func setupWith(t *testing.T, ai *assistant.Client) *env {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	cleanup(db)
	t.Cleanup(func() { cleanup(db); db.Close() })

	e := &env{t: t, db: db, tokens: map[string]string{}, ids: map[string]string{}, leads: map[string]string{}}
	mk := func(key, role string, active bool, staff bool) {
		var id string
		if err := db.QueryRow(`insert into auth.users (email) values ($1) returning id`, "zz-"+key+"@test.local").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if staff {
			if _, err := db.Exec(`insert into profiles (id, full_name, role, is_active) values ($1,$2,$3,$4)`, id, "ZZ "+key, role, active); err != nil {
				t.Fatal(err)
			}
		}
		e.ids[key], e.tokens[key] = id, token(id)
	}
	mk("owner", "owner", true, true)
	mk("admin", "admin", true, true)
	mk("salesa", "sales", true, true)
	mk("salesb", "sales", true, true)
	mk("editor", "editor", true, true)
	mk("inactive", "admin", false, true)
	mk("client", "", true, false) // valid account, not staff
	mk("pm", "project_manager", true, true)
	// Portal people: ordinary accounts. Whether they belong to an organization is set up by each test.
	for _, k := range []string{"ca1", "ca2", "cb1", "cout", "cdead", "cnew", "cother"} {
		mk(k, "", true, false)
	}

	lead := func(key, name, email, status string, created string) {
		var id string
		if err := db.QueryRow(`insert into project_inquiries (reference, full_name, email, description, status, source, consent_at, created_at, service_slug)
			values ($1,$2,$3,$4,$5::lead_status,'website',now(),$6::timestamptz,'ai-ml') returning id`,
			"ZZ-"+key, name, email, "Description for "+name+" <script>alert(1)</script>", status, created).Scan(&id); err != nil {
			t.Fatal(err)
		}
		e.leads[key] = id
	}
	lead("one", "ZZ Alice Mwangi", "zz-alice@test.local", "new", "2026-10-01T10:00:00Z")
	lead("two", "ZZ Bob Otieno", "zz-bob@test.local", "contacted", "2026-10-05T10:00:00Z")
	lead("pct", "ZZ 100% Real_Deal", "zz-pct@test.local", "new", "2026-10-06T10:00:00Z")
	lead("evil", "=HYPERLINK(\"http://evil\",\"x\")", "zz-evil@test.local", "new", "2026-10-07T10:00:00Z")

	r := chi.NewRouter()
	v := auth.NewVerifier(auth.Config{HS256Secret: testSecret}, auth.PGProfiles{DB: db}, quiet())
	e.mem = storage.NewMemory()
	e.files = &attachment.Service{DB: db, Store: e.mem, Log: quiet(), Set: attachment.Settings{MaxBytes: 1 << 20, MaxFiles: 3, PendingTTL: time.Hour, MaxPending: 1000}}
	e.pics = &media.Service{DB: db, Store: e.mem, MaxBytes: 1 << 20, Log: quiet()}
	e.mail = &mailSink{}
	notifier := &portal.Notifier{DB: db, Sender: e.mail, SiteURL: "https://site.test", Log: quiet(), Fallback: func(context.Context) []string { return []string{"team@test.local"} }}
	svc := Service{DB: db, Log: quiet(), AI: ai, Consult: &consult.Service{DB: db, Log: quiet()}, Files: e.files, Media: e.pics, Sender: e.mail, SiteURL: "https://site.test", Notifier: notifier}
	r.Route("/admin", func(r chi.Router) { r.Use(v.Middleware); svc.Routes(r) })
	r.Route("/portal", portal.Service{DB: db, Log: quiet(), Store: e.mem, Notify: notifier}.Routes(portal.Authenticator{Verifier: v, DB: db, Log: quiet()}, func(h http.Handler) http.Handler { return h }))
	e.h = r
	return e
}

func (e *env) do(method, path, who string, body any) (int, map[string]any, []byte) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/admin"+path, rd)
	if tk := e.tokens[who]; tk != "" {
		req.Header.Set("Authorization", "Bearer "+tk)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out, rr.Body.Bytes()
}

func data(m map[string]any) map[string]any { d, _ := m["data"].(map[string]any); return d }
func list(m map[string]any) []any          { d, _ := m["data"].([]any); return d }

func TestAccessControl(t *testing.T) {
	e := setup(t)
	cases := []struct {
		who, path string
		want      int
	}{
		{"", "/leads", 401},
		{"client", "/leads", 403}, // authenticated but not staff
		{"inactive", "/leads", 403},
		{"editor", "/leads", 403}, // editors do not see leads
		{"editor", "/leads/" + e.leads["one"], 403},
		{"salesa", "/leads", 200},
		{"admin", "/leads", 200},
		{"editor", "/me", 200},
		{"client", "/me", 403},
		{"salesa", "/leads/export.csv", 403}, // export is owner/admin only
		{"editor", "/leads/export.csv", 403},
		{"admin", "/leads/export.csv", 200},
	}
	for _, c := range cases {
		if code, _, _ := e.do("GET", c.path, c.who, nil); code != c.want {
			t.Errorf("%s GET %s: want %d got %d", c.who, c.path, c.want, code)
		}
	}
	if code, _, _ := e.do("PATCH", "/leads/"+e.leads["one"], "editor", map[string]any{"status": "won"}); code != 403 {
		t.Errorf("editor must not modify leads, got %d", code)
	}
	if code, _, _ := e.do("POST", "/leads/"+e.leads["one"]+"/notes", "client", map[string]any{"body": "x"}); code != 403 {
		t.Errorf("non-staff must not add notes, got %d", code)
	}
}

func TestListFiltersAndPaging(t *testing.T) {
	e := setup(t)
	count := func(qs string) int {
		code, m, _ := e.do("GET", "/leads?"+qs, "admin", nil)
		if code != 200 {
			t.Fatalf("%s: %d", qs, code)
		}
		return len(list(m))
	}
	if n := count("q=ZZ&pageSize=100"); n != 4 {
		t.Errorf("name search: %d", n)
	}
	if n := count("q=" + "100%25"); n != 1 {
		t.Errorf("literal percent search: %d", n)
	}
	if n := count("q=r_al"); n != 0 {
		t.Errorf("underscore must be literal: %d", n)
	}
	if n := count("q=ZZ&status=contacted"); n != 1 {
		t.Errorf("status filter: %d", n)
	}
	if n := count("q=ZZ&from=2026-10-05&to=2026-10-06"); n != 2 {
		t.Errorf("inclusive date range: %d", n)
	}
	if n := count("q=ZZ&assigned=unassigned"); n != 4 {
		t.Errorf("unassigned: %d", n)
	}
	if n := count("q=ZZ&service=ai-ml"); n != 4 {
		t.Errorf("service filter: %d", n)
	}
	_, m, _ := e.do("GET", "/leads?q=ZZ&pageSize=2&page=2", "admin", nil)
	meta := m["meta"].(map[string]any)
	if len(list(m)) != 2 || meta["total"].(float64) != 4 || meta["page"].(float64) != 2 {
		t.Errorf("paging wrong: %v", meta)
	}
	for _, bad := range []string{"status=bogus", "assigned=nope", "from=31-12-2026", "service=Bad_Slug"} {
		if code, _, _ := e.do("GET", "/leads?"+bad, "admin", nil); code != 422 {
			t.Errorf("%s should be 422, got %d", bad, code)
		}
	}
	if code, _, _ := e.do("GET", "/leads/not-a-uuid", "admin", nil); code != 404 {
		t.Errorf("bad id: %d", code)
	}
	if code, _, _ := e.do("GET", "/leads/00000000-0000-0000-0000-000000000000", "admin", nil); code != 404 {
		t.Errorf("missing lead: %d", code)
	}
}

func TestUpdateLeadRulesAndAudit(t *testing.T) {
	e := setup(t)
	id := e.leads["one"]
	patch := func(who string, body any) (int, map[string]any) {
		c, m, _ := e.do("PATCH", "/leads/"+id, who, body)
		return c, m
	}
	// status change records first response once
	if c, m := patch("salesa", map[string]any{"status": "contacted"}); c != 200 || data(m)["firstResponseAt"] == nil {
		t.Fatalf("status change: %d %v", c, m)
	}
	var first1 time.Time
	e.db.QueryRow(`select first_response_at from project_inquiries where id=$1`, id).Scan(&first1)
	time.Sleep(20 * time.Millisecond)
	patch("salesa", map[string]any{"status": "qualified"})
	var first2 time.Time
	e.db.QueryRow(`select first_response_at from project_inquiries where id=$1`, id).Scan(&first2)
	if !first1.Equal(first2) {
		t.Error("first_response_at must not change after the first response")
	}
	// validation
	for name, body := range map[string]any{
		"bad status":    map[string]any{"status": "bogus"},
		"unknown field": map[string]any{"fullName": "hacked"},
		"bad date":      map[string]any{"followUpAt": "tomorrow"},
		"bad assignee":  map[string]any{"assignedTo": "not-a-uuid"},
		"editor target": map[string]any{"assignedTo": e.ids["editor"]},
		"inactive tgt":  map[string]any{"assignedTo": e.ids["inactive"]},
	} {
		if c, _ := patch("admin", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	// sales may take a lead for themselves but not hand it to others or steal
	if c, _ := patch("salesa", map[string]any{"assignedTo": e.ids["salesb"]}); c != 403 {
		t.Errorf("sales assigning others: %d", c)
	}
	if c, m := patch("salesa", map[string]any{"assignedTo": e.ids["salesa"]}); c != 200 || data(m)["assignedName"] != "ZZ salesa" {
		t.Errorf("sales self-assign: %d %v", c, m)
	}
	if c, _ := patch("salesb", map[string]any{"assignedTo": nil}); c != 403 {
		t.Errorf("sales releasing someone else's lead: %d", c)
	}
	if c, _ := patch("admin", map[string]any{"assignedTo": e.ids["salesb"]}); c != 200 {
		t.Errorf("admin reassign: %d", c)
	}
	// follow-up set and clear
	if c, m := patch("admin", map[string]any{"followUpAt": "2026-11-02T09:00:00Z"}); c != 200 || data(m)["followUpAt"] == nil {
		t.Errorf("set follow-up: %d", c)
	}
	if c, m := patch("admin", map[string]any{"followUpAt": nil, "assignedTo": nil}); c != 200 || data(m)["followUpAt"] != nil || data(m)["assignedTo"] != nil {
		t.Errorf("clear: %d %v", c, m)
	}
	// no-op writes no audit entry
	var before, after int
	e.db.QueryRow(`select count(*) from audit_logs where entity='lead' and entity_id=$1`, id).Scan(&before)
	patch("admin", map[string]any{"status": "qualified"})
	e.db.QueryRow(`select count(*) from audit_logs where entity='lead' and entity_id=$1`, id).Scan(&after)
	if before != after {
		t.Error("a no-op update must not create an audit entry")
	}
	// audit trail visible on the lead
	_, m, _ := e.do("GET", "/leads/"+id, "admin", nil)
	act := data(m)["activity"].([]any)
	if len(act) < 5 || act[0].(map[string]any)["action"] == "" {
		t.Errorf("activity missing: %d entries", len(act))
	}
}

func TestNotesAndDetail(t *testing.T) {
	e := setup(t)
	id := e.leads["two"]
	if c, m, _ := e.do("POST", "/leads/"+id+"/notes", "salesa", map[string]any{"body": "  Called, wants a demo.  "}); c != 201 || data(m)["body"] != "Called, wants a demo." {
		t.Fatalf("add note: %d %v", c, m)
	}
	for name, body := range map[string]string{"empty": "   ", "too long": strings.Repeat("x", 4001)} {
		if c, _, _ := e.do("POST", "/leads/"+id+"/notes", "salesa", map[string]any{"body": body}); c != 422 {
			t.Errorf("%s note: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("POST", "/leads/00000000-0000-0000-0000-000000000000/notes", "salesa", map[string]any{"body": "x"}); c != 404 {
		t.Errorf("note on missing lead: %d", c)
	}
	_, m, raw := e.do("GET", "/leads/"+id, "salesa", nil)
	d := data(m)
	if len(d["notes"].([]any)) != 1 || d["notes"].([]any)[0].(map[string]any)["author"] != "ZZ salesa" {
		t.Errorf("notes not listed: %v", d["notes"])
	}
	// hostile visitor text is returned as inert JSON data, unmodified (the UI renders it as text)
	if !strings.Contains(d["description"].(string), "<script>alert(1)</script>") {
		t.Error("description should be returned verbatim as data")
	}
	if bytes.Contains(raw, []byte("Called, wants a demo")) == false {
		t.Error("note body missing from detail")
	}
	// the audit trail records that a note exists, never its text
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where entity_id=$1 and detail::text like '%wants a demo%'`, id).Scan(&n)
	if n != 0 {
		t.Error("note text must not be copied into the audit log")
	}
}

func TestExportCSV(t *testing.T) {
	e := setup(t)
	code, _, raw := e.do("GET", "/leads/export.csv?q=ZZ&status=new", "owner", nil)
	if code != 200 {
		t.Fatalf("export: %d", code)
	}
	csv := string(raw)
	if !strings.HasPrefix(csv, "reference,created_at,name,email") {
		t.Errorf("header wrong: %.60s", csv)
	}
	if strings.Contains(csv, ",=HYPERLINK") || !strings.Contains(csv, `'=HYPERLINK`) {
		t.Errorf("formula injection not neutralised:\n%s", csv)
	}
	if strings.Contains(csv, "Bob Otieno") {
		t.Error("filter ignored: contacted lead exported")
	}
	if strings.Contains(csv, "script") {
		t.Error("free-text description must not be exported")
	}
	var rows int
	var detail string
	e.db.QueryRow(`select (detail->>'rows')::int, detail::text from audit_logs where action='leads.exported' and actor_id=$1 order by id desc limit 1`, e.ids["owner"]).Scan(&rows, &detail)
	if rows != 3 || !strings.Contains(detail, `"status": "new"`) && !strings.Contains(detail, `"status":"new"`) {
		t.Errorf("export audit wrong: rows=%d detail=%s", rows, detail)
	}
}

func TestDashboardByRole(t *testing.T) {
	e := setup(t)
	_, m, _ := e.do("GET", "/dashboard", "owner", nil)
	d := data(m)
	by := d["leadsByStatus"].(map[string]any)
	if by["new"].(float64) < 3 || d["unassignedNew"] == nil || d["recentActivity"] == nil {
		t.Errorf("owner dashboard incomplete: %v", d)
	}
	_, m, _ = e.do("GET", "/dashboard", "salesa", nil)
	d = data(m)
	if d["leadsByStatus"] == nil || d["recentActivity"] != nil {
		t.Errorf("sales should see lead stats but not the activity feed: %v", d)
	}
	_, m, _ = e.do("GET", "/dashboard", "editor", nil)
	d = data(m)
	if d["leadsByStatus"] != nil || d["recentActivity"] != nil || d["published"] == nil {
		t.Errorf("editor must not see lead data: %v", d)
	}
}
