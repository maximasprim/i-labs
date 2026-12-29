package catalog

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

type Handler struct {
	Store Store
	Log   *slog.Logger
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type pageMeta struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

func (h Handler) Routes(r chi.Router) {
	r.Get("/projects", h.listProjects)
	r.Get("/projects/facets", h.projectFacets)
	r.Get("/projects/{slug}", h.getProject)
	r.Get("/products", h.listProducts)
	r.Get("/products/facets", h.productFacets)
	r.Get("/products/{slug}", h.getProduct)
	r.Get("/articles", h.listArticles)
	r.Get("/articles/facets", h.articleFacets)
	r.Get("/articles/{slug}", h.getArticle)
}

func page(r *http.Request) Page {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if p < 1 {
		p = 1
	}
	s, err := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if err != nil || s < 1 {
		s = 12
	}
	if s > 50 {
		s = 50
	}
	return Page{Page: p, PageSize: s}
}

// slugParam returns the query value only when it is a valid slug-like token; anything else is ignored.
func slugParam(r *http.Request, k string) string {
	v := r.URL.Query().Get(k)
	if len(v) > 100 || (v != "" && !slugRe.MatchString(v)) {
		return ""
	}
	return v
}

func (h Handler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "That item was not found.", nil)
		return
	}
	h.Log.Error("catalog error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
}

func cache(w http.ResponseWriter) { w.Header().Set("Cache-Control", "public, max-age=60") }

func (h Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	pg := page(r)
	items, total, err := h.Store.ListProjects(r.Context(), ProjectFilter{Page: pg, Industry: slugParam(r, "industry"), Type: slugParam(r, "type"), Tech: slugParam(r, "tech")})
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []Project{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: items, Meta: pageMeta{pg.Page, pg.PageSize, total}})
}

func (h Handler) getProject(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		h.fail(w, ErrNotFound)
		return
	}
	p, err := h.Store.GetProject(r.Context(), slug)
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: p})
}

func (h Handler) projectFacets(w http.ResponseWriter, r *http.Request) {
	f, err := h.Store.ProjectFacets(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: f})
}

func (h Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	pg := page(r)
	items, total, err := h.Store.ListProducts(r.Context(), ProductFilter{Page: pg, Category: strings.TrimSpace(r.URL.Query().Get("category")), Stage: slugParam(r, "stage"), Ownership: slugParam(r, "ownership")})
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []Product{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: items, Meta: pageMeta{pg.Page, pg.PageSize, total}})
}

func (h Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		h.fail(w, ErrNotFound)
		return
	}
	p, err := h.Store.GetProduct(r.Context(), slug)
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: p})
}

func (h Handler) productFacets(w http.ResponseWriter, r *http.Request) {
	f, err := h.Store.ProductFacets(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: f})
}

func (h Handler) listArticles(w http.ResponseWriter, r *http.Request) {
	pg := page(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 100 {
		q = q[:100]
	}
	items, total, err := h.Store.ListArticles(r.Context(), ArticleFilter{Page: pg, Q: q, Category: slugParam(r, "category"), Tag: slugParam(r, "tag")})
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []Article{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: items, Meta: pageMeta{pg.Page, pg.PageSize, total}})
}

func (h Handler) getArticle(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		h.fail(w, ErrNotFound)
		return
	}
	a, related, err := h.Store.GetArticle(r.Context(), slug)
	if err != nil {
		h.fail(w, err)
		return
	}
	if related == nil {
		related = []Article{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"article": a, "related": related}})
}

func (h Handler) articleFacets(w http.ResponseWriter, r *http.Request) {
	f, err := h.Store.ArticleFacets(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: f})
}
