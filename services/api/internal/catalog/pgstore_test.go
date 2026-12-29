package catalog

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

// Integration test: needs TEST_DATABASE_URL with migrations applied. Inserts clearly named
// test rows and removes them afterwards, so it can run against a scratch database repeatedly.
func TestPGStorePublishing(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	cleanup := func() {
		exec(`delete from product_articles where product_id in (select id from products where slug like 'zz-test-%')`)
		exec(`delete from product_projects where product_id in (select id from products where slug like 'zz-test-%')`)
		exec(`delete from products where slug like 'zz-test-%'`)
		exec(`delete from projects where slug like 'zz-test-%'`)
		exec(`delete from articles where slug like 'zz-test-%'`)
		exec(`delete from authors where slug like 'zz-test-%'`)
		exec(`delete from article_categories where slug like 'zz-test-%'`)
		exec(`delete from article_tags where slug like 'zz-test-%'`)
		exec(`delete from technologies where slug like 'zz-test-%'`)
	}
	cleanup()
	defer cleanup()

	// Technologies and projects
	exec(`insert into technologies (slug, name, category) values ('zz-test-go', 'ZZGo', 'backend')`)
	exec(`insert into projects (slug, name, designation, industry_slug, solution_type, status) values
		('zz-test-pub','ZZ Published','demonstration','fintech','platform','published'),
		('zz-test-draft','ZZ Draft','demonstration','fintech','platform','draft'),
		('zz-test-arch','ZZ Archived','demonstration','fintech','platform','archived')`)
	exec(`insert into project_technologies select p.id, t.id from projects p, technologies t where p.slug='zz-test-pub' and t.slug='zz-test-go'`)

	s := PGStore{DB: db}
	pr, total, err := s.ListProjects(ctx, ProjectFilter{Page: Page{1, 50}, Industry: "fintech"})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range pr {
		seen[p.Slug] = true
	}
	if !seen["zz-test-pub"] || seen["zz-test-draft"] || seen["zz-test-arch"] {
		t.Fatalf("project visibility wrong: %v (total %d)", seen, total)
	}
	byTech, _, _ := s.ListProjects(ctx, ProjectFilter{Page: Page{1, 50}, Tech: "zz-test-go"})
	if len(byTech) != 1 || byTech[0].Technologies[0] != "ZZGo" {
		t.Fatalf("tech filter wrong: %+v", byTech)
	}
	if _, err := s.GetProject(ctx, "zz-test-draft"); err != ErrNotFound {
		t.Fatalf("draft must be hidden, got %v", err)
	}

	// Articles: published, future-dated, scheduled-due, scheduled-future, draft
	exec(`insert into authors (slug, name, bio) values ('zz-test-author','ZZ Author','Writes tests')`)
	exec(`insert into article_categories (slug, name) values ('zz-test-cat','ZZ Category')`)
	exec(`insert into article_tags (slug, name) values ('zz-test-tag','ZZ Tag')`)
	exec(`insert into articles (slug, title, excerpt, body_md, author_id, category_id, status, publish_at)
		select v.slug, v.title, 'excerpt', v.body, a.id, c.id, v.status::publish_status, v.at::timestamptz
		from (values
		  ('zz-test-live','ZZ Live','one two three 100% real_deal','published', now() - interval '1 day'),
		  ('zz-test-future','ZZ Future','body','published', now() + interval '2 days'),
		  ('zz-test-sched-due','ZZ Scheduled Due','body','scheduled', now() - interval '1 hour'),
		  ('zz-test-sched-future','ZZ Scheduled Future','body','scheduled', now() + interval '1 day'),
		  ('zz-test-article-draft','ZZ Draft','body','draft', null)
		) as v(slug,title,body,status,at), authors a, article_categories c
		where a.slug='zz-test-author' and c.slug='zz-test-cat'`)
	exec(`insert into article_tag_links select a.id, t.id from articles a, article_tags t where a.slug='zz-test-live' and t.slug='zz-test-tag'`)

	arts, _, err := s.ListArticles(ctx, ArticleFilter{Page: Page{1, 50}, Category: "zz-test-cat"})
	if err != nil {
		t.Fatal(err)
	}
	vis := map[string]bool{}
	for _, a := range arts {
		vis[a.Slug] = true
	}
	if !vis["zz-test-live"] || !vis["zz-test-sched-due"] || vis["zz-test-future"] || vis["zz-test-sched-future"] || vis["zz-test-article-draft"] {
		t.Fatalf("article visibility wrong: %v", vis)
	}
	// search: wildcard characters are literal, not patterns
	for q, want := range map[string]int{"real_deal": 1, "100%": 1, "%": 1, "r_al": 0, "ZZ Live": 1} {
		got, _, err := s.ListArticles(ctx, ArticleFilter{Page: Page{1, 50}, Q: q, Category: "zz-test-cat"})
		if err != nil || len(got) != want {
			t.Fatalf("search %q: want %d got %d err=%v", q, want, len(got), err)
		}
	}
	byTag, _, _ := s.ListArticles(ctx, ArticleFilter{Page: Page{1, 50}, Tag: "zz-test-tag"})
	if len(byTag) != 1 || byTag[0].Slug != "zz-test-live" {
		t.Fatalf("tag filter wrong: %+v", byTag)
	}
	a, related, err := s.GetArticle(ctx, "zz-test-live")
	if err != nil || a.BodyMD == "" || a.AuthorName != "ZZ Author" || a.ReadingMinutes < 1 || len(related) != 1 || related[0].Slug != "zz-test-sched-due" {
		t.Fatalf("detail wrong: %+v related=%+v err=%v", a, related, err)
	}
	if _, _, err := s.GetArticle(ctx, "zz-test-future"); err != ErrNotFound {
		t.Fatalf("future article must be hidden, got %v", err)
	}
	// Pagination
	_, total, _ = s.ListArticles(ctx, ArticleFilter{Page: Page{2, 1}, Category: "zz-test-cat"})
	if total != 2 {
		t.Fatalf("total across pages: %d", total)
	}

	// Products and relations
	exec(`insert into products (slug, name, category, stage, ownership, status, website_url) values
		('zz-test-prod','ZZ Product','AI tool','beta','owned','published','https://example.com'),
		('zz-test-prod-draft','ZZ Hidden','AI tool','live','owned','draft',null)`)
	exec(`insert into product_projects select p.id, j.id from products p, projects j where p.slug='zz-test-prod' and j.slug in ('zz-test-pub','zz-test-draft')`)
	exec(`insert into product_articles select p.id, a.id from products p, articles a where p.slug='zz-test-prod' and a.slug in ('zz-test-live','zz-test-future')`)
	prod, err := s.GetProduct(ctx, "zz-test-prod")
	if err != nil || len(prod.RelatedProjects) != 1 || prod.RelatedProjects[0].Slug != "zz-test-pub" || len(prod.RelatedArticles) != 1 {
		t.Fatalf("related content must exclude unpublished: %+v err=%v", prod, err)
	}
	if _, err := s.GetProduct(ctx, "zz-test-prod-draft"); err != ErrNotFound {
		t.Fatalf("draft product must be hidden")
	}
	list, _, _ := s.ListProducts(ctx, ProductFilter{Page: Page{1, 50}, Stage: "beta"})
	if len(list) != 1 || list[0].Slug != "zz-test-prod" {
		t.Fatalf("stage filter wrong: %+v", list)
	}
	// Bad URLs are rejected by the database itself
	if _, err := db.ExecContext(ctx, `insert into products (slug,name,category,website_url) values ('zz-test-bad','x','x','javascript:alert(1)')`); err == nil {
		t.Fatal("javascript: URL must be rejected by the check constraint")
	}
}
