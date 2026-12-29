package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/primus-solutions/api/internal/catalog"
)

func siteEnv(t *testing.T) (*env, catalog.PGStore) {
	e := setup(t)
	clean := func() {
		_, _ = e.db.Exec(`delete from faqs where question like 'ZZ %'`)
		_, _ = e.db.Exec(`delete from industries where slug like 'zz-%'`)
		_, _ = e.db.Exec(`delete from services where slug like 'zz-%'`)
		_, _ = e.db.Exec(`delete from technologies where slug like 'zz-%'`)
		_, _ = e.db.Exec(`delete from service_categories where slug like 'zz-%'`)
	}
	clean()
	t.Cleanup(clean)
	return e, catalog.PGStore{DB: e.db}
}

func goodService(slug string) map[string]any {
	return map[string]any{"slug": slug, "title": "ZZ " + slug, "summary": "A service made by the tests.", "category": "ZZ Cat", "problem": "A real problem to solve.",
		"solution": "A real way to solve it.", "deliverables": []string{"One thing", "Another thing"}, "technologies": []string{"Go"}, "featured": true, "sortOrder": 5, "status": "published"}
}

func hasField(m map[string]any, field string) bool {
	errObj, _ := m["error"].(map[string]any)
	fields, _ := errObj["fields"].(map[string]any)
	_, ok := fields[field]
	return ok
}

func TestSiteContentPermissions(t *testing.T) {
	e, _ := siteEnv(t)
	for _, path := range []string{"/services", "/industries", "/faqs", "/technologies"} {
		for who, want := range map[string]int{"": 401, "client": 403, "inactive": 403, "salesa": 403, "salesb": 403, "editor": 200, "admin": 200, "owner": 200} {
			if code, _, _ := e.do("GET", path, who, nil); code != want {
				t.Errorf("GET %s as %q: want %d got %d", path, who, want, code)
			}
			wantPost := map[int]int{200: 422, 401: 401, 403: 403}[want]
			if code, _, _ := e.do("POST", path, who, map[string]any{}); code != wantPost {
				t.Errorf("POST %s as %q: want %d got %d", path, who, wantPost, code)
			}
		}
	}
}

func TestServiceLifecycleAndPublicVisibility(t *testing.T) {
	e, pub := siteEnv(t)
	ctx := context.Background()
	visible := func(slug string) bool { _, err := pub.GetService(ctx, slug); return err == nil }

	draft := goodService("zz-svc")
	draft["status"] = "draft"
	delete(draft, "problem")
	delete(draft, "solution")
	draft["deliverables"] = []string{}
	code, m, _ := e.do("POST", "/services", "editor", draft)
	if code != 201 {
		t.Fatalf("a draft needs only a title, summary and category: %d %v", code, m)
	}
	sid := id(m)
	if visible("zz-svc") {
		t.Fatal("a draft must not be public")
	}

	pubIn := goodService("zz-svc")
	pubIn["problem"], pubIn["solution"], pubIn["deliverables"] = "", "", []string{}
	code, m, _ = e.do("PUT", "/services/"+sid, "editor", pubIn)
	if code != 422 || !hasField(m, "problem") || !hasField(m, "solution") || !hasField(m, "deliverables") {
		t.Fatalf("publishing needs the problem, the solution and a deliverable: %d %v", code, m)
	}
	if visible("zz-svc") {
		t.Fatal("a refused publish must leave it hidden")
	}

	code, _, _ = e.do("PUT", "/services/"+sid, "editor", goodService("zz-svc"))
	if code != 200 || !visible("zz-svc") {
		t.Fatalf("publishing with everything filled in: %d visible=%v", code, visible("zz-svc"))
	}
	got, _ := pub.GetService(ctx, "zz-svc")
	if got.Category != "ZZ Cat" || !got.Featured || got.Problem != "A real problem to solve." || len(got.Deliverables) != 2 || got.Technologies[0] != "Go" {
		t.Errorf("what visitors see: %+v", got)
	}

	_, m, _ = e.do("GET", "/services/"+sid, "owner", nil)
	d := data(m)
	if d["slug"] != "zz-svc" || d["category"] != "ZZ Cat" || d["featured"] != true || d["sortOrder"].(float64) != 5 || d["status"] != "published" {
		t.Errorf("the editor must get back what it saved: %v", d)
	}

	// the same name again is a conflict, not a second page
	if code, m, _ := e.do("POST", "/services", "editor", goodService("zz-svc")); code != 409 {
		t.Errorf("a repeated address: want 409 got %d %v", code, m)
	}
	// a second service in the same category reuses it
	e.do("POST", "/services", "editor", goodService("zz-svc2"))
	var cats int
	_ = e.db.QueryRow(`select count(*) from service_categories where slug = 'zz-cat'`).Scan(&cats)
	if cats != 1 {
		t.Errorf("one category, reused: %d", cats)
	}

	// each rule, one at a time
	for name, mut := range map[string]func(map[string]any){
		"title":        func(x map[string]any) { x["title"] = "x" },
		"summary":      func(x map[string]any) { x["summary"] = "short" },
		"category":     func(x map[string]any) { x["category"] = "" },
		"slug":         func(x map[string]any) { x["slug"] = "Bad Slug!" },
		"sortOrder":    func(x map[string]any) { x["sortOrder"] = 20000 },
		"status":       func(x map[string]any) { x["status"] = "scheduled" },
		"deliverables": func(x map[string]any) { x["deliverables"] = make([]string, 13) },
		"problem":      func(x map[string]any) { x["problem"] = strings.Repeat("p", 1201) },
	} {
		in := goodService("zz-rules")
		mut(in)
		if code, m, _ := e.do("POST", "/services", "editor", in); code != 422 || !hasField(m, name) {
			t.Errorf("%s: want a 422 naming the field, got %d %v", name, code, m)
		}
	}

	// archiving hides it again, and the audit log says who did what without copying the text
	arch := goodService("zz-svc")
	arch["status"] = "archived"
	e.do("PUT", "/services/"+sid, "admin", arch)
	if visible("zz-svc") {
		t.Error("an archived service must disappear from the site")
	}
	var n int
	var detail string
	_ = e.db.QueryRow(`select count(*), coalesce(max(detail::text), '') from audit_logs where entity = 'service' and entity_id = $1`, sid).Scan(&n, &detail)
	if n != 3 || !strings.Contains(detail, "previousStatus") || strings.Contains(detail, "real problem") || strings.Contains(detail, "A service made") {
		t.Errorf("audit: %d entries, latest %s", n, detail)
	}
	if code, _, _ := e.do("GET", "/services/"+ZeroUUID, "owner", nil); code != 404 {
		t.Errorf("unknown id: %d", code)
	}
	if code, _, _ := e.do("PUT", "/services/not-a-uuid", "owner", goodService("zz-x")); code != 404 {
		t.Errorf("bad id: %d", code)
	}
	if code, _, _ := e.do("PUT", "/services/"+ZeroUUID, "owner", goodService("zz-x")); code != 404 {
		t.Errorf("unknown id on save: %d", code)
	}
}

const ZeroUUID = "00000000-0000-0000-0000-000000000000"

func TestRenamingAServiceKeepsIndustryLinks(t *testing.T) {
	e, pub := siteEnv(t)
	ctx := context.Background()
	_, m, _ := e.do("POST", "/services", "editor", goodService("zz-old-name"))
	sid := id(m)
	e.do("POST", "/services", "editor", goodService("zz-stays"))
	code, m, _ := e.do("POST", "/industries", "editor", map[string]any{"slug": "zz-ind", "name": "ZZ Industry", "summary": "An industry for tests.", "needs": []string{"A need"},
		"serviceSlugs": []string{"zz-stays", "zz-old-name"}, "sortOrder": 1, "status": "published"})
	if code != 201 {
		t.Fatalf("industry: %d %v", code, m)
	}
	renamed := goodService("zz-new-name")
	if code, _, _ := e.do("PUT", "/services/"+sid, "editor", renamed); code != 200 {
		t.Fatal(code)
	}
	ind, err := pub.GetIndustry(ctx, "zz-ind")
	if err != nil || strings.Join(ind.ServiceSlugs, ",") != "zz-stays,zz-new-name" {
		t.Fatalf("the industry should follow the rename, in the same position: %v %+v", err, ind)
	}
	// an unrelated edit must not touch the links
	e.do("PUT", "/services/"+sid, "editor", renamed)
	if ind, _ = pub.GetIndustry(ctx, "zz-ind"); strings.Join(ind.ServiceSlugs, ",") != "zz-stays,zz-new-name" {
		t.Errorf("links changed by a save that renamed nothing: %v", ind.ServiceSlugs)
	}
}

func TestIndustryLifecycle(t *testing.T) {
	e, pub := siteEnv(t)
	ctx := context.Background()
	e.do("POST", "/services", "editor", goodService("zz-linkable"))
	in := map[string]any{"slug": "zz-ind-a", "name": "ZZ Industry A", "summary": "An industry for tests.", "needs": []string{"Need one"}, "serviceSlugs": []string{"zz-linkable"}, "sortOrder": 7, "status": "published"}
	code, m, _ := e.do("POST", "/industries", "editor", in)
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	iid := id(m)
	if got, err := pub.GetIndustry(ctx, "zz-ind-a"); err != nil || got.Name != "ZZ Industry A" || got.ServiceSlugs[0] != "zz-linkable" {
		t.Errorf("public view: %v %+v", err, got)
	}
	bad := map[string]any{"slug": "zz-ind-b", "name": "ZZ B", "summary": "An industry for tests.", "needs": []string{"x"}, "serviceSlugs": []string{"zz-linkable", "zz-does-not-exist"}, "status": "draft"}
	if code, m, _ := e.do("POST", "/industries", "editor", bad); code != 422 || !hasField(m, "serviceSlugs") {
		t.Errorf("a link to a service that does not exist is refused: %d %v", code, m)
	}
	var n int
	_ = e.db.QueryRow(`select count(*) from industries where slug = 'zz-ind-b'`).Scan(&n)
	if n != 0 {
		t.Error("a refused save must store nothing")
	}
	bad["serviceSlugs"], bad["needs"], bad["status"] = []string{}, []string{}, "published"
	if code, m, _ := e.do("POST", "/industries", "editor", bad); code != 422 || !hasField(m, "needs") {
		t.Errorf("publishing needs at least one need: %d %v", code, m)
	}
	if code, _, _ := e.do("POST", "/industries", "editor", in); code != 409 {
		t.Errorf("repeated address: %d", code)
	}
	in["status"], in["name"] = "archived", "ZZ Industry A renamed"
	e.do("PUT", "/industries/"+iid, "admin", in)
	if _, err := pub.GetIndustry(ctx, "zz-ind-a"); err == nil {
		t.Error("an archived industry disappears from the site")
	}
	_, m, _ = e.do("GET", "/industries/"+iid, "owner", nil)
	if d := data(m); d["name"] != "ZZ Industry A renamed" || len(d["serviceSlugs"].([]any)) != 1 || d["sortOrder"].(float64) != 7 {
		t.Errorf("round trip: %v", d)
	}
}

func TestFaqLifecycle(t *testing.T) {
	e, pub := siteEnv(t)
	ctx := context.Background()
	e.do("POST", "/services", "editor", goodService("zz-faq-svc"))
	general := map[string]any{"question": "ZZ is this a general question?", "answer": "Yes, it is general.", "sortOrder": 1, "status": "published"}
	code, m, _ := e.do("POST", "/faqs", "editor", general)
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	gid := id(m)
	about := map[string]any{"serviceSlug": "zz-faq-svc", "question": "ZZ is this about a service?", "answer": "Yes, about that service.", "sortOrder": 1, "status": "published"}
	code, m, _ = e.do("POST", "/faqs", "editor", about)
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	aid := id(m)
	svc, _ := pub.GetService(ctx, "zz-faq-svc")
	if len(svc.Faqs) != 1 || svc.Faqs[0].Question != "ZZ is this about a service?" {
		t.Errorf("a question about a service shows on that service: %+v", svc.Faqs)
	}
	gen, _ := pub.GeneralFaqs(ctx)
	found := 0
	for _, f := range gen {
		if strings.HasPrefix(f.Question, "ZZ is this a general") {
			found++
		}
		if strings.HasPrefix(f.Question, "ZZ is this about") {
			t.Error("a question about a service must not appear in the general list")
		}
	}
	if found != 1 {
		t.Errorf("general list: %d", found)
	}
	about["serviceSlug"] = "zz-nope"
	if code, m, _ := e.do("PUT", "/faqs/"+aid, "editor", about); code != 422 || !hasField(m, "serviceSlug") {
		t.Errorf("unknown service: %d %v", code, m)
	}
	// hide the service and its questions go with it, even though they are still marked published
	arch := goodService("zz-faq-svc")
	arch["status"] = "archived"
	_, m, _ = e.do("GET", "/services", "owner", nil)
	var sid string
	for _, r := range list(m) {
		if r.(map[string]any)["slug"] == "zz-faq-svc" {
			sid = r.(map[string]any)["id"].(string)
		}
	}
	e.do("PUT", "/services/"+sid, "editor", arch)
	var visibleCount int
	_ = e.db.QueryRow(`select count(*) from faqs where question like 'ZZ is this about%' and status = 'published'`).Scan(&visibleCount)
	if visibleCount != 1 {
		t.Fatal("test setup: the question is still published")
	}
	if _, err := pub.GetService(ctx, "zz-faq-svc"); err == nil {
		t.Error("archived service still visible")
	}
	// turn a service question into a general one
	about["serviceSlug"] = ""
	if code, _, _ := e.do("PUT", "/faqs/"+aid, "editor", about); code != 200 {
		t.Errorf("moving to general: %d", code)
	}
	_, m, _ = e.do("GET", "/faqs/"+aid, "owner", nil)
	if data(m)["serviceSlug"] != "" {
		t.Errorf("now general: %v", data(m))
	}
	for name, mut := range map[string]func(map[string]any){
		"question": func(x map[string]any) { x["question"] = "ZZ?" }, "answer": func(x map[string]any) { x["answer"] = "no" },
		"serviceSlug": func(x map[string]any) { x["serviceSlug"] = "Bad Slug" }, "status": func(x map[string]any) { x["status"] = "scheduled" },
		"sortOrder": func(x map[string]any) { x["sortOrder"] = -1 },
	} {
		in := map[string]any{"question": "ZZ valid question here?", "answer": "A valid answer.", "status": "draft"}
		mut(in)
		if code, m, _ := e.do("POST", "/faqs", "editor", in); code != 422 || !hasField(m, name) {
			t.Errorf("%s: %d %v", name, code, m)
		}
	}
	_ = gid
	var n int
	var detail string
	_ = e.db.QueryRow(`select count(*), max(detail::text) from audit_logs where entity = 'faq' and entity_id = $1`, aid).Scan(&n, &detail)
	if n < 1 || strings.Contains(detail, "service") && strings.Contains(detail, "Yes, about") {
		t.Errorf("audit: %d %s", n, detail)
	}
}

func TestTechnologyLifecycle(t *testing.T) {
	e, pub := siteEnv(t)
	ctx := context.Background()
	code, m, _ := e.do("POST", "/technologies", "editor", map[string]any{"name": "ZZ Next.js", "category": "ZZ Frontend", "sortOrder": 0, "status": "published"})
	if code != 201 {
		t.Fatalf("%d %v", code, m)
	}
	tid := id(m)
	_, m, _ = e.do("GET", "/technologies/"+tid, "owner", nil)
	if data(m)["slug"] != "zz-next-js" {
		t.Errorf("the address comes from the name: %v", data(m))
	}
	groups, _ := pub.Technologies(ctx)
	if groups[0].Category != "ZZ Frontend" || groups[0].Items[0] != "ZZ Next.js" {
		t.Errorf("public catalogue: %+v", groups[0])
	}
	for _, dup := range []string{"ZZ Next.js", "zz next js", "ZZ NEXT-JS"} {
		code, m, _ := e.do("POST", "/technologies", "editor", map[string]any{"name": dup, "category": "ZZ Frontend", "status": "draft"})
		errObj, _ := m["error"].(map[string]any)
		if code != 409 || errObj["code"] != "name_taken" {
			t.Errorf("%q should clash with the existing one: %d %v", dup, code, m)
		}
	}
	for name, in := range map[string]map[string]any{
		"name":      {"name": "!!!", "category": "ZZ Group"},
		"category":  {"name": "ZZ Fine", "category": "x"},
		"sortOrder": {"name": "ZZ Fine", "category": "ZZ Group", "sortOrder": 99999},
		"status":    {"name": "ZZ Fine", "category": "ZZ Group", "status": "scheduled"},
	} {
		if code, m, _ := e.do("POST", "/technologies", "editor", in); code != 422 || !hasField(m, name) {
			t.Errorf("%s: %d %v", name, code, m)
		}
	}
	e.do("PUT", "/technologies/"+tid, "editor", map[string]any{"name": "ZZ Next.js", "category": "ZZ Frontend", "sortOrder": 1, "status": "archived"})
	groups, _ = pub.Technologies(ctx)
	if groups[0].Category == "ZZ Frontend" {
		t.Error("an archived technology leaves the catalogue")
	}
}

func TestSiteListsSearchFilterAndPage(t *testing.T) {
	e, _ := siteEnv(t)
	for i, slug := range []string{"zz-list-a", "zz-list-b", "zz-list-c"} {
		in := goodService(slug)
		in["sortOrder"] = i
		if i == 2 {
			in["status"] = "draft"
		}
		e.do("POST", "/services", "editor", in)
	}
	_, m, _ := e.do("GET", "/services?q=zz-list&pageSize=2", "editor", nil)
	meta, _ := m["meta"].(map[string]any)
	if len(list(m)) != 2 || meta["total"].(float64) != 3 || meta["pageSize"].(float64) != 2 {
		t.Errorf("search and paging: %v", m)
	}
	_, m, _ = e.do("GET", "/services?q=zz-list&status=draft", "editor", nil)
	if len(list(m)) != 1 || list(m)[0].(map[string]any)["slug"] != "zz-list-c" || list(m)[0].(map[string]any)["extra"] != "ZZ Cat" {
		t.Errorf("status filter: %v", m)
	}
	if code, _, _ := e.do("GET", "/services?status=bogus", "editor", nil); code != 422 {
		t.Errorf("bad filter: %d", code)
	}
	for _, path := range []string{"/industries", "/faqs", "/technologies"} {
		code, m, _ := e.do("GET", path+"?pageSize=1", "editor", nil)
		if code != 200 || len(list(m)) != 1 {
			t.Errorf("%s list: %d %v", path, code, m)
		}
		var rows []map[string]any
		b, _ := json.Marshal(list(m))
		_ = json.Unmarshal(b, &rows)
		for _, k := range []string{"id", "slug", "title", "status", "extra", "updatedAt"} {
			if _, ok := rows[0][k]; !ok {
				t.Errorf("%s rows must carry %s: %v", path, k, rows[0])
			}
		}
	}
}
