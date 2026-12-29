package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	_ "github.com/lib/pq"
)

func siteDB(t *testing.T) (*sql.DB, func(string, ...any)) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	clean := func() {
		_, _ = db.Exec(`delete from faqs where question like 'ZZ %'`)
		_, _ = db.Exec(`delete from services where slug like 'zz-%'`)
		_, _ = db.Exec(`delete from industries where slug like 'zz-%'`)
		_, _ = db.Exec(`delete from technologies where slug like 'zz-%'`)
		_, _ = db.Exec(`delete from service_categories where slug like 'zz-%'`)
	}
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	return db, exec
}

func TestSiteContentOnlyShowsWhatIsPublished(t *testing.T) {
	_, exec := siteDB(t)
	exec(`insert into service_categories (slug, name, sort_order) values ('zz-cat', 'ZZ Category', -5)`)
	cat := `(select id from service_categories where slug = 'zz-cat')`
	exec(`insert into services (category_id, slug, title, summary, problem, solution, deliverables, technologies, is_featured, sort_order, status) values
		(` + cat + `, 'zz-pub-late',  'ZZ Published late',  'A published service listed second.', 'A problem.', 'A solution.', '["One","Two"]', '["Go"]', true,  20, 'published'),
		(` + cat + `, 'zz-pub-early', 'ZZ Published early', 'A published service listed first.',  null,         null,          '[]',          '[]',     false, 10, 'published'),
		(` + cat + `, 'zz-draft',     'ZZ Draft',           'A draft service nobody may see.',    'p',          's',           '[]',          '[]',     false, 5,  'draft'),
		(` + cat + `, 'zz-archived',  'ZZ Archived',        'An archived service nobody sees.',   'p',          's',           '[]',          '[]',     false, 6,  'archived')`)
	lateID := `(select id from services where slug = 'zz-pub-late')`
	exec(`insert into faqs (service_id, question, answer, sort_order, status) values
		(` + lateID + `, 'ZZ second published question?', 'Answer two.',   20, 'published'),
		(` + lateID + `, 'ZZ first published question?',  'Answer one.',   10, 'published'),
		(` + lateID + `, 'ZZ draft question?',            'Never shown.',  5,  'draft'),
		(` + lateID + `, 'ZZ archived question?',         'Never shown.',  6,  'archived'),
		((select id from services where slug = 'zz-draft'), 'ZZ published question of a draft service?', 'Never shown.', 1, 'published'),
		(null, 'ZZ general published?', 'Shown.',       10, 'published'),
		(null, 'ZZ general draft?',     'Never shown.', 5,  'draft')`)
	exec(`insert into industries (slug, name, summary, needs, service_slugs, sort_order, status) values
		('zz-ind-pub',   'ZZ Industry', 'A published industry.', '["Need one","Need two"]', '["zz-pub-late","zz-draft","zz-archived","zz-missing","zz-pub-early"]', -5, 'published'),
		('zz-ind-draft', 'ZZ Draft Industry', 'A draft industry.', '[]', '[]', -4, 'draft')`)
	exec(`insert into technologies (slug, name, category, sort_order, status) values
		('zz-t-b', 'ZZ Tech B', 'ZZ Group', -20, 'published'), ('zz-t-a', 'ZZ Tech A', 'ZZ Group', -30, 'published'), ('zz-t-d', 'ZZ Tech Draft', 'ZZ Group', -40, 'draft'),
		('zz-t-x', 'ZZ Tech X', 'ZZ Hidden Group', -99, 'draft')`)

	s := PGStore{DB: mustDB(t)}
	ctx := context.Background()

	svcs, err := s.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var zz []ServiceView
	for _, v := range svcs {
		if strings.HasPrefix(v.Slug, "zz-") {
			zz = append(zz, v)
		}
	}
	if len(zz) != 2 || zz[0].Slug != "zz-pub-early" || zz[1].Slug != "zz-pub-late" {
		t.Fatalf("only the two published services, in the order staff set: %+v", zz)
	}
	if svcs[0].Slug != "zz-pub-early" {
		t.Errorf("services follow their category's order, and this category was set first: first is %s", svcs[0].Slug)
	}
	late := zz[1]
	if late.Category != "ZZ Category" || !late.Featured || late.Problem != "A problem." || strings.Join(late.Deliverables, ",") != "One,Two" || strings.Join(late.Technologies, ",") != "Go" {
		t.Errorf("service fields: %+v", late)
	}
	if len(late.Faqs) != 2 || late.Faqs[0].Question != "ZZ first published question?" || late.Faqs[1].Question != "ZZ second published question?" {
		t.Errorf("only published questions, in the order staff set: %+v", late.Faqs)
	}
	if e := zz[0]; e.Problem != "" || e.Faqs == nil || e.Deliverables == nil || e.Technologies == nil {
		t.Errorf("empty values must be empty, never null (the website relies on it): %+v", e)
	}

	got, err := s.GetService(ctx, "zz-pub-late")
	if err != nil || got.Title != "ZZ Published late" || len(got.Faqs) != 2 {
		t.Fatalf("GetService: %v %+v", err, got)
	}
	for _, slug := range []string{"zz-draft", "zz-archived", "zz-nothing"} {
		if _, err := s.GetService(ctx, slug); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s must be not found, got %v", slug, err)
		}
	}

	inds, err := s.ListIndustries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ind *IndustryView
	for i, v := range inds {
		if v.Slug == "zz-ind-draft" {
			t.Error("a draft industry must not be listed")
		}
		if v.Slug == "zz-ind-pub" {
			ind = &inds[i]
		}
	}
	if ind == nil || strings.Join(ind.ServiceSlugs, ",") != "zz-pub-late,zz-pub-early" {
		t.Fatalf("an industry lists only services that are published right now, in the order staff set: %+v", ind)
	}
	if strings.Join(ind.Needs, "|") != "Need one|Need two" {
		t.Errorf("needs: %v", ind.Needs)
	}
	if _, err := s.GetIndustry(ctx, "zz-ind-draft"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a draft industry is not found: %v", err)
	}
	if one, err := s.GetIndustry(ctx, "zz-ind-pub"); err != nil || one.Name != "ZZ Industry" {
		t.Errorf("GetIndustry: %v %+v", err, one)
	}

	faqs, err := s.GeneralFaqs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var general []string
	for _, f := range faqs {
		if strings.HasPrefix(f.Question, "ZZ ") {
			general = append(general, f.Question)
		}
	}
	if len(general) != 1 || general[0] != "ZZ general published?" {
		t.Errorf("general questions are published ones with no service: %v", general)
	}

	groups, err := s.Technologies(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if groups[0].Category != "ZZ Group" || strings.Join(groups[0].Items, ",") != "ZZ Tech A,ZZ Tech B" {
		t.Errorf("groups follow their first entry, items their order, and drafts are left out: %+v", groups[0])
	}
	for _, g := range groups {
		if g.Category == "ZZ Hidden Group" {
			t.Error("a group with only draft entries must not appear")
		}
	}
}

func mustDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// ---------- handler, with a fake store ----------

type fakeSite struct {
	services []ServiceView
	err      error
	asked    *[]string // the addresses the store was asked about
}

func (f fakeSite) ListServices(context.Context) ([]ServiceView, error) { return f.services, f.err }
func (f fakeSite) GetService(_ context.Context, slug string) (*ServiceView, error) {
	if f.asked != nil {
		*f.asked = append(*f.asked, slug)
	}
	for i := range f.services {
		if f.services[i].Slug == slug {
			return &f.services[i], f.err
		}
	}
	return nil, ErrNotFound
}
func (f fakeSite) ListIndustries(context.Context) ([]IndustryView, error) { return nil, f.err }
func (f fakeSite) GetIndustry(context.Context, string) (*IndustryView, error) {
	return nil, ErrNotFound
}
func (f fakeSite) GeneralFaqs(context.Context) ([]FaqView, error)        { return nil, f.err }
func (f fakeSite) Technologies(context.Context) ([]TechGroupView, error) { return nil, f.err }

func siteGet(h SiteHandler, path string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	h.Routes(r)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
	return rr
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSiteHandlerAnswersListsAsEmptyArraysNeverNull(t *testing.T) {
	h := SiteHandler{Store: fakeSite{}, Log: quietLog()}
	for _, p := range []string{"/services", "/industries", "/faqs", "/technologies"} {
		rr := siteGet(h, p)
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"data":[]`) {
			t.Errorf("%s: %d %s", p, rr.Code, rr.Body.String())
		}
		if rr.Header().Get("Cache-Control") == "" {
			t.Errorf("%s should be cacheable", p)
		}
	}
}

func TestSiteHandlerRefusesBadAddressesAndHidesErrors(t *testing.T) {
	h := SiteHandler{Store: fakeSite{services: []ServiceView{{Slug: "good-one"}}}, Log: quietLog()}
	for _, p := range []string{"/services/Bad_Slug", "/services/..%2F..%2Fetc", "/services/a--", "/services/" + strings.Repeat("a", 300), "/services/no-such", "/industries/Bad_Slug"} {
		if rr := siteGet(h, p); rr.Code != 404 {
			t.Errorf("%s: want 404, got %d", p, rr.Code)
		}
	}
	if rr := siteGet(h, "/services/good-one"); rr.Code != 200 {
		t.Errorf("a real slug: %d", rr.Code)
	}
	boom := SiteHandler{Store: fakeSite{err: errors.New("pq: password authentication failed for user postgres")}, Log: quietLog()}
	rr := siteGet(boom, "/services")
	var body map[string]map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if rr.Code != http.StatusInternalServerError || strings.Contains(rr.Body.String(), "password") || body["error"]["code"] != "internal_error" {
		t.Errorf("a failure must give a plain 500 with no internal detail: %d %s", rr.Code, rr.Body.String())
	}
}

func TestMalformedAddressesNeverReachTheStore(t *testing.T) {
	var asked []string
	h := SiteHandler{Store: fakeSite{asked: &asked}, Log: quietLog()}
	for _, p := range []string{"/services/Bad_Slug", "/services/..%2F..%2Fetc", "/services/a--", "/services/UPPER", "/services/" + strings.Repeat("a", 300) + "!"} {
		siteGet(h, p)
	}
	if len(asked) != 0 {
		t.Errorf("the store was asked about %v: a malformed address must be refused before it gets there", asked)
	}
	siteGet(h, "/services/fine-slug")
	if len(asked) != 1 || asked[0] != "fine-slug" {
		t.Errorf("a well-formed address should reach the store: %v", asked)
	}
}

func TestEmptySiteStoreKeepsTheEndpointsWorkingWithoutADatabase(t *testing.T) {
	h := SiteHandler{Store: EmptySiteStore{}, Log: quietLog()}
	if rr := siteGet(h, "/services"); rr.Code != 200 || !strings.Contains(rr.Body.String(), `"data":[]`) {
		t.Errorf("%d %s", rr.Code, rr.Body.String())
	}
	if rr := siteGet(h, "/services/web-development"); rr.Code != 404 {
		t.Errorf("%d", rr.Code)
	}
}

func TestPublishedServiceSlugsListsOnlyPublishedOnes(t *testing.T) {
	_, exec := siteDB(t)
	exec(`insert into services (slug, title, summary, status) values
		('zz-live', 'ZZ Live', 'A published service for this test.', 'published'), ('zz-hidden', 'ZZ Hidden', 'A draft service for this test.', 'draft'), ('zz-gone', 'ZZ Gone', 'An archived service for this test.', 'archived')`)
	slugs, err := PGStore{DB: mustDB(t)}.PublishedServiceSlugs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, s := range slugs {
		got[s] = true
	}
	if !got["zz-live"] || got["zz-hidden"] || got["zz-gone"] {
		t.Errorf("only published services: %v", slugs)
	}
	if !got["web-development"] {
		t.Errorf("the starting services should be there too: %v", slugs)
	}
}
