package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/primus-solutions/api/internal/catalog"
)

func id(m map[string]any) string { return data(m)["id"].(string) }

func TestContentPermissions(t *testing.T) {
	e := setup(t)
	body := map[string]any{"title": "ZZ Permissions", "slug": "zz-perm", "bodyMd": "A reasonably long article body for tests."}
	for who, want := range map[string]int{"": 401, "client": 403, "salesa": 403, "inactive": 403, "editor": 201} {
		code, _, _ := e.do("POST", "/articles", who, body)
		if code != want {
			t.Errorf("%q create article: want %d got %d", who, want, code)
		}
		body["slug"] = "zz-perm-" + who // avoid slug clash on later iterations
	}
	if code, _, _ := e.do("GET", "/articles", "salesa", nil); code != 403 {
		t.Errorf("sales must not list articles: %d", code)
	}
	if code, _, _ := e.do("POST", "/products", "salesa", map[string]any{"name": "ZZ x", "category": "x"}); code != 403 {
		t.Errorf("sales must not create products: %d", code)
	}
}

func TestArticleLifecycleAndPublicVisibility(t *testing.T) {
	e := setup(t)
	pub := catalog.PGStore{DB: e.db}
	visible := func(slug string) bool {
		_, _, err := pub.GetArticle(context.Background(), slug)
		return err == nil
	}

	code, m, _ := e.do("POST", "/articles", "editor", map[string]any{
		"title": "ZZ Hello World!", "bodyMd": "Body text that is long enough.", "categoryName": "ZZ Guides", "tags": []string{"ZZ Security", "zz security", "ZZ Cloud"},
	})
	if code != 201 {
		t.Fatalf("create: %d %v", code, m)
	}
	aid := id(m)
	_, got, _ := e.do("GET", "/articles/"+aid, "editor", nil)
	d := data(got)
	if d["slug"] != "zz-hello-world" || d["status"] != "draft" || len(d["tags"].([]any)) != 2 || d["categoryName"] != "ZZ Guides" || d["authorName"] != "ZZ editor" {
		t.Fatalf("created article wrong: %v", d)
	}
	if visible("zz-hello-world") {
		t.Fatal("a draft must not be public")
	}

	put := func(extra map[string]any) (int, map[string]any) {
		b := map[string]any{"title": "ZZ Hello World!", "slug": "zz-hello-world", "bodyMd": "Body text that is long enough."}
		for k, v := range extra {
			b[k] = v
		}
		c, mm, _ := e.do("PUT", "/articles/"+aid, "editor", b)
		return c, mm
	}
	if c, _ := put(map[string]any{"status": "published"}); c != 200 || !visible("zz-hello-world") {
		t.Fatalf("published article must be public (code %d)", c)
	}
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if c, _ := put(map[string]any{"status": "scheduled", "publishAt": future}); c != 200 || visible("zz-hello-world") {
		t.Fatal("a scheduled-future article must not be public yet")
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if c, _ := put(map[string]any{"status": "scheduled", "publishAt": past}); c != 200 || !visible("zz-hello-world") {
		t.Fatal("a scheduled article whose time has come must be public")
	}
	if c, _ := put(map[string]any{"status": "archived"}); c != 200 || visible("zz-hello-world") {
		t.Fatal("an archived article must disappear from the public site")
	}

	// second article by the same editor reuses the same author record
	e.do("POST", "/articles", "editor", map[string]any{"title": "ZZ Second", "slug": "zz-second"})
	var authors int
	e.db.QueryRow(`select count(*) from authors where profile_id = $1`, e.ids["editor"]).Scan(&authors)
	if authors != 1 {
		t.Errorf("one author row per staff member, got %d", authors)
	}
	// audit trail exists and never holds article text
	var n, leaked int
	e.db.QueryRow(`select count(*) from audit_logs where entity='article' and entity_id=$1 and actor_id=$2`, aid, e.ids["editor"]).Scan(&n)
	e.db.QueryRow(`select count(*) from audit_logs where entity_id=$1 and detail::text like '%long enough%'`, aid).Scan(&leaked)
	if n < 5 || leaked != 0 {
		t.Errorf("audit: %d entries, %d leaking body text", n, leaked)
	}
}

func TestArticleValidation(t *testing.T) {
	e := setup(t)
	good := func() map[string]any {
		return map[string]any{"title": "ZZ Valid Title", "slug": "zz-valid", "bodyMd": "Body text that is long enough."}
	}
	with := func(k string, v any) map[string]any { b := good(); b[k] = v; return b }
	bad := map[string]map[string]any{
		"short title":          with("title", "ab"),
		"bad slug":             with("slug", "Bad Slug!"),
		"unknown status":       with("status", "live"),
		"publish without body": {"title": "ZZ Valid Title", "slug": "zz-v2", "status": "published", "bodyMd": "short"},
		"scheduled no date":    with("status", "scheduled"),
		"javascript canonical": with("canonicalUrl", "javascript:alert(1)"),
		"http canonical":       with("canonicalUrl", "http://example.com/a"),
		"too many tags":        with("tags", []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10", "a11"}),
		"symbol-only tag":      with("tags", []string{"!!!"}),
		"reading minutes":      with("readingMinutes", 999),
		"long excerpt":         with("excerpt", strings.Repeat("x", 501)),
	}
	for name, b := range bad {
		if code, _, _ := e.do("POST", "/articles", "editor", b); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	if code, _, _ := e.do("POST", "/articles", "editor", with("surprise", true)); code != 400 {
		t.Errorf("unknown JSON field: want 400 got %d", code)
	}
	if code, _, _ := e.do("POST", "/articles", "editor", good()); code != 201 {
		t.Fatalf("valid article: %d", code)
	}
	if code, m, _ := e.do("POST", "/articles", "editor", good()); code != 409 || m["error"].(map[string]any)["code"] != "slug_taken" {
		t.Errorf("duplicate slug: want 409 got %d", code)
	}
	if code, _, _ := e.do("GET", "/articles/00000000-0000-0000-0000-000000000000", "editor", nil); code != 404 {
		t.Errorf("missing article: %d", code)
	}
	if code, _, _ := e.do("PUT", "/articles/00000000-0000-0000-0000-000000000000", "editor", good()); code != 404 {
		t.Errorf("update missing article: %d", code)
	}
	// list filters; wildcard characters are literal
	e.do("POST", "/articles", "editor", map[string]any{"title": "ZZ 100% Literal", "slug": "zz-literal"})
	for q, want := range map[string]int{"q=ZZ&pageSize=100": 2, "q=100%25": 1, "q=r_al": 0, "q=ZZ&status=draft": 2, "q=ZZ&status=published": 0} {
		_, m, _ := e.do("GET", "/articles?"+q, "editor", nil)
		if len(list(m)) != want {
			t.Errorf("list %s: want %d got %d", q, want, len(list(m)))
		}
	}
	if code, _, _ := e.do("GET", "/articles?status=bogus", "editor", nil); code != 422 {
		t.Errorf("bad status filter: %d", code)
	}
}

func TestProjectsEndToEnd(t *testing.T) {
	e := setup(t)
	pub := catalog.PGStore{DB: e.db}
	base := func() map[string]any {
		return map[string]any{"name": "ZZ Demo Platform", "designation": "demonstration", "industrySlug": "fintech", "solutionType": "platform",
			"challenge": "Teams tracked everything in spreadsheets.", "solution": "A small web platform with roles.", "technologies": []string{"ZZ Golang", "ZZ Postgres"},
			"images": []map[string]string{{"url": "https://example.com/a.png", "alt": "Dashboard screenshot"}}}
	}
	with := func(k string, v any) map[string]any { b := base(); b[k] = v; return b }
	bad := map[string]map[string]any{
		"bad designation":     with("designation", "customer"),
		"solution type shape": with("solutionType", "Web App!"),
		"javascript link":     with("externalUrl", "javascript:alert(1)"),
		"http image":          with("images", []map[string]string{{"url": "http://example.com/a.png", "alt": "x image"}}),
		"image without alt":   with("images", []map[string]string{{"url": "https://example.com/a.png", "alt": ""}}),
		"too many images":     with("images", make([]map[string]string, 9)),
		"scheduled project":   with("status", "scheduled"),
		"publish no solution": {"name": "ZZ Thin", "designation": "client", "status": "published", "challenge": "A challenge that is long enough."},
	}
	for name, b := range bad {
		if code, _, _ := e.do("POST", "/projects", "editor", b); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	code, m, _ := e.do("POST", "/projects", "editor", base())
	if code != 201 {
		t.Fatalf("create project: %d %v", code, m)
	}
	pid := id(m)
	if _, err := pub.GetProject(context.Background(), "zz-demo-platform"); err != catalog.ErrNotFound {
		t.Fatal("draft project must be hidden")
	}
	pubBody := base()
	pubBody["status"] = "published"
	if code, _, _ := e.do("PUT", "/projects/"+pid, "editor", pubBody); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	p, err := pub.GetProject(context.Background(), "zz-demo-platform")
	if err != nil || len(p.Technologies) != 2 || p.Results != "" || len(p.Images) != 1 {
		t.Fatalf("public project wrong: %+v err=%v", p, err)
	}
	// filters on the public API work with the technologies created here
	list, total, _ := pub.ListProjects(context.Background(), catalog.ProjectFilter{Page: catalog.Page{Page: 1, PageSize: 50}, Tech: "zz-golang"})
	if total != 1 || len(list) != 1 {
		t.Errorf("tech filter: %d", total)
	}
	_, got, _ := e.do("GET", "/projects/"+pid, "editor", nil)
	if len(data(got)["technologies"].([]any)) != 2 {
		t.Errorf("admin detail missing technologies: %v", data(got))
	}
}

func TestProductsEndToEnd(t *testing.T) {
	e := setup(t)
	pub := catalog.PGStore{DB: e.db}
	base := func() map[string]any {
		return map[string]any{"name": "ZZ Assistant", "category": "AI tool", "problem": "Support teams answer the same questions daily.", "features": []string{"Answers from documents", "Human handover"}, "techStack": []string{"Go", "Python"}}
	}
	with := func(k string, v any) map[string]any { b := base(); b[k] = v; return b }
	bad := map[string]map[string]any{
		"unknown stage":      with("stage", "launched"),
		"unknown ownership":  with("ownership", "mine"),
		"javascript demo":    with("demoUrl", "javascript:alert(1)"),
		"live no link":       {"name": "ZZ Live", "category": "x tool", "problem": "A long enough problem.", "stage": "live", "status": "published"},
		"publish no problem": {"name": "ZZ NoProb", "category": "x tool", "status": "published"},
		"too many features":  with("features", make([]string, 13)),
	}
	delete(bad, "too many features") // empty strings are dropped, so build a real oversized list below
	for name, b := range bad {
		if code, _, _ := e.do("POST", "/products", "editor", b); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	many := make([]string, 13)
	for i := range many {
		many[i] = "Feature " + string(rune('A'+i))
	}
	if code, _, _ := e.do("POST", "/products", "editor", with("features", many)); code != 422 {
		t.Errorf("13 features: want 422 got %d", code)
	}
	b := base()
	b["stage"], b["ownership"], b["status"], b["demoUrl"] = "beta", "experimental", "published", "https://example.com/demo"
	code, m, _ := e.do("POST", "/products", "editor", b)
	if code != 201 {
		t.Fatalf("create product: %d %v", code, m)
	}
	p, err := pub.GetProduct(context.Background(), "zz-assistant")
	if err != nil || p.Stage != "beta" || p.Ownership != "experimental" || len(p.Features) != 2 || p.DemoURL == "" {
		t.Fatalf("public product wrong: %+v err=%v", p, err)
	}
	// archive removes it from the public site
	b["status"] = "archived"
	if code, _, _ := e.do("PUT", "/products/"+id(m), "editor", b); code != 200 {
		t.Fatalf("archive: %d", code)
	}
	if _, err := pub.GetProduct(context.Background(), "zz-assistant"); err != catalog.ErrNotFound {
		t.Fatal("archived product must be hidden")
	}
	// defaults for a minimal product
	code, m, _ = e.do("POST", "/products", "editor", map[string]any{"name": "ZZ Minimal", "category": "Platform"})
	_, got, _ := e.do("GET", "/products/"+id(m), "editor", nil)
	if code != 201 || data(got)["stage"] != "concept" || data(got)["ownership"] != "owned" || data(got)["status"] != "draft" {
		t.Errorf("defaults wrong: %v", data(got))
	}
}
