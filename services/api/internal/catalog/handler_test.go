package catalog

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-chi/chi/v5"
)

type recStore struct {
	EmptyStore
	gotArticle ArticleFilter
	gotProject ProjectFilter
}

func (r *recStore) ListArticles(_ context.Context, f ArticleFilter) ([]Article, int, error) {
	r.gotArticle = f
	return nil, 0, nil
}
func (r *recStore) ListProjects(_ context.Context, f ProjectFilter) ([]Project, int, error) {
	r.gotProject = f
	return nil, 0, nil
}

func server(s Store) http.Handler {
	r := chi.NewRouter()
	Handler{Store: s, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}.Routes(r)
	return r
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	return rr
}

func TestEmptyListsReturnEmptyArrayNotNull(t *testing.T) {
	for _, p := range []string{"/projects", "/products", "/articles"} {
		rr := get(server(EmptyStore{}), p)
		if rr.Code != 200 {
			t.Fatalf("%s code=%d", p, rr.Code)
		}
		var out struct {
			Data []any          `json:"data"`
			Meta map[string]int `json:"meta"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out.Data == nil || out.Meta["total"] != 0 {
			t.Fatalf("%s body=%s", p, rr.Body.String())
		}
	}
}

func TestNotFoundAndBadSlug(t *testing.T) {
	h := server(EmptyStore{})
	for _, p := range []string{"/projects/nope", "/products/nope", "/articles/nope", "/articles/Bad_Slug!", "/projects/..%2Fetc"} {
		if rr := get(h, p); rr.Code != http.StatusNotFound {
			t.Fatalf("%s code=%d", p, rr.Code)
		}
	}
}

func TestPaginationClampAndFilterSanitising(t *testing.T) {
	st := &recStore{}
	h := server(st)
	get(h, "/articles?page=-4&pageSize=9999&q=%20hello%20&category=ok-cat&tag=Bad%20Tag")
	f := st.gotArticle
	if f.Page.Page != 1 || f.PageSize != 50 || f.Q != "hello" || f.Category != "ok-cat" || f.Tag != "" {
		t.Fatalf("unexpected filter %+v", f)
	}
	get(h, "/projects?industry=fintech&tech="+url.QueryEscape("'; drop table projects;--"))
	if st.gotProject.Industry != "fintech" || st.gotProject.Tech != "" {
		t.Fatalf("unexpected project filter %+v", st.gotProject)
	}
}

func TestFacetsRouteNotShadowedBySlug(t *testing.T) {
	rr := get(server(EmptyStore{}), "/articles/facets")
	if rr.Code != 200 {
		t.Fatalf("facets code=%d", rr.Code)
	}
}

func TestLikeEscape(t *testing.T) {
	if got := likeEscape(`50%_off\`); got != `50\%\_off\\` {
		t.Fatalf("got %q", got)
	}
}
