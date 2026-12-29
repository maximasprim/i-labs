package catalog

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

func TestSearchTermsAreBoundedPlainWords(t *testing.T) {
	got := searchTerms(`We NEED a portal!!! "clinic" OR 1=1; drop table articles -- (patients) & | ! :* portal`)
	want := []string{"portal", "clinic", "drop", "table", "articles", "patients"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v want %v", got, want)
	}
	for _, w := range got {
		if strings.ContainsAny(w, `"&|!:*()-;=`) {
			t.Fatalf("operator survived in %q", w)
		}
	}
	if n := len(searchTerms(strings.Repeat("alpha beta gamma delta epsilon zeta theta iota kappa lambda mu nu xi ", 3))); n > 10 {
		t.Fatalf("too many terms: %d", n)
	}
	if len(searchTerms("   ?? !! a b")) != 0 {
		t.Fatal("expected no terms")
	}
}

// Integration test: needs TEST_DATABASE_URL with migrations applied. Uses clearly named rows removed afterwards.
func TestSearchArticleRefsOnlyReturnsVisibleArticles(t *testing.T) {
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
	cleanup := func() { exec(`delete from articles where slug like 'zz-rel-%'`) }
	cleanup()
	defer cleanup()

	body := "Zephyrquartz integration guide. " + strings.Repeat("Zephyrquartz connects systems safely. ", 6)
	exec(`insert into articles (slug, title, excerpt, body_md, status, publish_at) values
		('zz-rel-pub',    'Zephyrquartz for clinics', 'How zephyrquartz helps', $1, 'published', now() - interval '1 day'),
		('zz-rel-draft',  'Zephyrquartz draft',       'draft',                  $1, 'draft', null),
		('zz-rel-arch',   'Zephyrquartz archived',    'archived',               $1, 'archived', now() - interval '1 day'),
		('zz-rel-future', 'Zephyrquartz scheduled',   'later',                  $1, 'scheduled', now() + interval '1 day'),
		('zz-rel-due',    'Zephyrquartz due',         'due',                    $1, 'scheduled', now() - interval '1 hour'),
		('zz-rel-other',  'Unrelated gardening tips', 'plants',                 'Water the plants and prune roses.', 'published', now() - interval '1 day')`, body)

	s := PGStore{DB: db}
	refs, err := s.SearchArticleRefs(ctx, "We need zephyrquartz for our clinic", 5)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ArticleRef{}
	for _, r := range refs {
		got[r.Slug] = r
	}
	for _, slug := range []string{"zz-rel-pub", "zz-rel-due"} {
		if _, ok := got[slug]; !ok {
			t.Errorf("%s should be returned, got %v", slug, refs)
		}
	}
	for _, slug := range []string{"zz-rel-draft", "zz-rel-arch", "zz-rel-future", "zz-rel-other"} {
		if _, ok := got[slug]; ok {
			t.Errorf("%s must never be returned", slug)
		}
	}
	if sn := got["zz-rel-pub"].Snippet; sn == "" || strings.ContainsAny(sn, "<>") {
		t.Errorf("snippet should be plain text, got %q", sn)
	}

	// Operators, quotes and injection attempts are plain words: no error, and nothing hidden is revealed.
	for _, q := range []string{`"zephyrquartz" & !draft | (x`, `zephyrquartz'; drop table articles; --`, `:* ) ( \`, ``} {
		out, err := s.SearchArticleRefs(ctx, q, 5)
		if err != nil {
			t.Errorf("query %q failed: %v", q, err)
		}
		for _, r := range out {
			if r.Slug == "zz-rel-draft" || r.Slug == "zz-rel-arch" || r.Slug == "zz-rel-future" {
				t.Errorf("query %q exposed %s", q, r.Slug)
			}
		}
	}
	var n int
	exec(`select 1`)
	if err := db.QueryRowContext(ctx, `select count(*) from articles where slug like 'zz-rel-%'`).Scan(&n); err != nil || n != 6 {
		t.Fatalf("articles table damaged: %d %v", n, err)
	}

	if out, _ := s.SearchArticleRefs(ctx, "zephyrquartz", 1); len(out) != 1 {
		t.Errorf("limit not applied: %d", len(out))
	}
	if out, _ := s.SearchArticleRefs(ctx, "zephyrquartz", 99); len(out) > 5 {
		t.Errorf("limit not capped: %d", len(out))
	}
}
