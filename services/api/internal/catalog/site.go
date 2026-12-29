package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

// Services, industries, general questions and the technology catalogue, as staff manage them in the admin area.
// Only published rows are ever returned. This is a separate store and handler so the project, product and article
// catalogue above does not change.

type FaqView struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type ServiceView struct {
	Slug         string    `json:"slug"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary"`
	Category     string    `json:"category"`
	Problem      string    `json:"problem"`
	Solution     string    `json:"solution"`
	Deliverables []string  `json:"deliverables"`
	Technologies []string  `json:"technologies"`
	Featured     bool      `json:"featured"`
	Faqs         []FaqView `json:"faqs"`
}

type IndustryView struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	Summary      string   `json:"summary"`
	Needs        []string `json:"needs"`
	ServiceSlugs []string `json:"serviceSlugs"`
}

type TechGroupView struct {
	Category string   `json:"category"`
	Items    []string `json:"items"`
}

type SiteStore interface {
	ListServices(ctx context.Context) ([]ServiceView, error)
	GetService(ctx context.Context, slug string) (*ServiceView, error)
	ListIndustries(ctx context.Context) ([]IndustryView, error)
	GetIndustry(ctx context.Context, slug string) (*IndustryView, error)
	GeneralFaqs(ctx context.Context) ([]FaqView, error)
	Technologies(ctx context.Context) ([]TechGroupView, error)
}

const serviceSelect = `
	select s.slug, s.title, s.summary, coalesce(sc.name, 'Other'), coalesce(s.problem, ''), coalesce(s.solution, ''),
	       s.deliverables, s.technologies, s.is_featured,
	       coalesce((select jsonb_agg(jsonb_build_object('question', f.question, 'answer', f.answer) order by f.sort_order, f.created_at)
	                   from faqs f where f.service_id = s.id and f.status = 'published'), '[]'::jsonb)
	  from services s left join service_categories sc on sc.id = s.category_id
	 where s.status = 'published'`

func scanService(sc interface{ Scan(...any) error }) (ServiceView, error) {
	var v ServiceView
	var del, tech, faqs []byte
	if err := sc.Scan(&v.Slug, &v.Title, &v.Summary, &v.Category, &v.Problem, &v.Solution, &del, &tech, &v.Featured, &faqs); err != nil {
		return v, err
	}
	_ = json.Unmarshal(del, &v.Deliverables)
	_ = json.Unmarshal(tech, &v.Technologies)
	_ = json.Unmarshal(faqs, &v.Faqs)
	if v.Deliverables == nil {
		v.Deliverables = []string{}
	}
	if v.Technologies == nil {
		v.Technologies = []string{}
	}
	if v.Faqs == nil {
		v.Faqs = []FaqView{}
	}
	return v, nil
}

// ListServices returns published services grouped by category order, then in the order staff set.
func (s PGStore) ListServices(ctx context.Context) ([]ServiceView, error) {
	rows, err := s.DB.QueryContext(ctx, serviceSelect+` order by coalesce(sc.sort_order, 9999), s.sort_order, s.title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServiceView{}
	for rows.Next() {
		v, err := scanService(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s PGStore) GetService(ctx context.Context, slug string) (*ServiceView, error) {
	v, err := scanService(s.DB.QueryRowContext(ctx, serviceSelect+` and s.slug = $1`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// An industry lists only the services that are published right now, even if staff linked one that was archived later.
const industrySelect = `
	select i.slug, i.name, i.summary, i.needs,
	       coalesce((select jsonb_agg(x.slug order by x.n)
	                   from jsonb_array_elements_text(i.service_slugs) with ordinality as x(slug, n)
	                  where exists (select 1 from services s where s.slug = x.slug and s.status = 'published')), '[]'::jsonb)
	  from industries i where i.status = 'published'`

func scanIndustry(sc interface{ Scan(...any) error }) (IndustryView, error) {
	var v IndustryView
	var needs, svc []byte
	if err := sc.Scan(&v.Slug, &v.Name, &v.Summary, &needs, &svc); err != nil {
		return v, err
	}
	_ = json.Unmarshal(needs, &v.Needs)
	_ = json.Unmarshal(svc, &v.ServiceSlugs)
	if v.Needs == nil {
		v.Needs = []string{}
	}
	if v.ServiceSlugs == nil {
		v.ServiceSlugs = []string{}
	}
	return v, nil
}

func (s PGStore) ListIndustries(ctx context.Context) ([]IndustryView, error) {
	rows, err := s.DB.QueryContext(ctx, industrySelect+` order by i.sort_order, i.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IndustryView{}
	for rows.Next() {
		v, err := scanIndustry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s PGStore) GetIndustry(ctx context.Context, slug string) (*IndustryView, error) {
	v, err := scanIndustry(s.DB.QueryRowContext(ctx, industrySelect+` and i.slug = $1`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// GeneralFaqs are the published questions that belong to no particular service.
func (s PGStore) GeneralFaqs(ctx context.Context) ([]FaqView, error) {
	rows, err := s.DB.QueryContext(ctx, `select question, answer from faqs where service_id is null and status = 'published' order by sort_order, created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FaqView{}
	for rows.Next() {
		var f FaqView
		if err := rows.Scan(&f.Question, &f.Answer); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Technologies returns the published catalogue grouped by category, groups in the order of their first entry.
func (s PGStore) Technologies(ctx context.Context) ([]TechGroupView, error) {
	rows, err := s.DB.QueryContext(ctx, `
		select t.category, t.name from technologies t where t.status = 'published'
		 order by (select min(x.sort_order) from technologies x where x.category = t.category and x.status = 'published'), t.category, t.sort_order, t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TechGroupView{}
	for rows.Next() {
		var cat, name string
		if err := rows.Scan(&cat, &name); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].Category != cat {
			out = append(out, TechGroupView{Category: cat, Items: []string{}})
		}
		out[len(out)-1].Items = append(out[len(out)-1].Items, name)
	}
	return out, rows.Err()
}

// SiteHandler serves the public endpoints for the content above.
type SiteHandler struct {
	Store SiteStore
	Log   *slog.Logger
}

func (h SiteHandler) Routes(r chi.Router) {
	r.Get("/services", h.listServices)
	r.Get("/services/{slug}", h.getService)
	r.Get("/industries", h.listIndustries)
	r.Get("/industries/{slug}", h.getIndustry)
	r.Get("/faqs", h.faqs)
	r.Get("/technologies", h.technologies)
}

func (h SiteHandler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "That item was not found.", nil)
		return
	}
	h.Log.Error("site content error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
}

func (h SiteHandler) listServices(w http.ResponseWriter, r *http.Request) {
	v, err := h.Store.ListServices(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if v == nil {
		v = []ServiceView{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (h SiteHandler) getService(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		h.fail(w, ErrNotFound)
		return
	}
	v, err := h.Store.GetService(r.Context(), slug)
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (h SiteHandler) listIndustries(w http.ResponseWriter, r *http.Request) {
	v, err := h.Store.ListIndustries(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if v == nil {
		v = []IndustryView{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (h SiteHandler) getIndustry(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		h.fail(w, ErrNotFound)
		return
	}
	v, err := h.Store.GetIndustry(r.Context(), slug)
	if err != nil {
		h.fail(w, err)
		return
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (h SiteHandler) faqs(w http.ResponseWriter, r *http.Request) {
	v, err := h.Store.GeneralFaqs(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if v == nil {
		v = []FaqView{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (h SiteHandler) technologies(w http.ResponseWriter, r *http.Request) {
	v, err := h.Store.Technologies(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if v == nil {
		v = []TechGroupView{}
	}
	cache(w)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

// EmptySiteStore is used when no database is configured: every list is empty and every lookup is "not found".
type EmptySiteStore struct{}

func (EmptySiteStore) ListServices(context.Context) ([]ServiceView, error) {
	return []ServiceView{}, nil
}
func (EmptySiteStore) GetService(context.Context, string) (*ServiceView, error) {
	return nil, ErrNotFound
}
func (EmptySiteStore) ListIndustries(context.Context) ([]IndustryView, error) {
	return []IndustryView{}, nil
}
func (EmptySiteStore) GetIndustry(context.Context, string) (*IndustryView, error) {
	return nil, ErrNotFound
}
func (EmptySiteStore) GeneralFaqs(context.Context) ([]FaqView, error) { return []FaqView{}, nil }
func (EmptySiteStore) Technologies(context.Context) ([]TechGroupView, error) {
	return []TechGroupView{}, nil
}

// PublishedServiceSlugs lists the web addresses of the services that are published right now.
func (s PGStore) PublishedServiceSlugs(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `select slug from services where status = 'published'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return nil, err
		}
		out = append(out, slug)
	}
	return out, rows.Err()
}
