package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

// Services, industries, FAQs and the technology catalogue. Owners, admins and editors manage them. Nothing is deleted:
// archive instead, so a link someone shared never turns into a mystery.

func (s Service) siteContentRoutes(r chi.Router) {
	r.Get("/services", s.listSiteServices)
	r.Post("/services", s.saveSiteService)
	r.Get("/services/{id}", s.getSiteService)
	r.Put("/services/{id}", s.saveSiteService)

	r.Get("/industries", s.listSiteIndustries)
	r.Post("/industries", s.saveSiteIndustry)
	r.Get("/industries/{id}", s.getSiteIndustry)
	r.Put("/industries/{id}", s.saveSiteIndustry)

	r.Get("/faqs", s.listSiteFaqs)
	r.Post("/faqs", s.saveSiteFaq)
	r.Get("/faqs/{id}", s.getSiteFaq)
	r.Put("/faqs/{id}", s.saveSiteFaq)

	r.Get("/technologies", s.listSiteTechnologies)
	r.Post("/technologies", s.saveSiteTechnology)
	r.Get("/technologies/{id}", s.getSiteTechnology)
	r.Put("/technologies/{id}", s.saveSiteTechnology)
}

func sortOrder(p problems, v int) {
	if v < 0 || v > 10000 {
		p["sortOrder"] = "Use a number from 0 to 10000. Lower numbers come first."
	}
}

func statusOf(p problems, in *string) {
	if *in == "" {
		*in = "draft"
	}
	if !pubStatuses[*in] || *in == "scheduled" {
		p["status"] = "Choose draft, published or archived."
	}
}

func jsonList(v []string) []byte {
	b, _ := json.Marshal(append([]string{}, v...))
	return b
}

func listOf(b []byte) []string {
	var out []string
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func (s Service) begin(w http.ResponseWriter, r *http.Request) (*sql.Tx, bool) {
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		s.fail(w, err)
		return nil, false
	}
	return tx, true
}

func (s Service) auditSave(ctx context.Context, tx *sql.Tx, actor, entity string, creating bool, id string, detail map[string]string) error {
	action := entity + ".updated"
	if creating {
		action = entity + ".created"
	}
	return audit(ctx, tx, actor, action, entity, id, detail)
}

// ---------- services ----------

type SiteServiceInput struct {
	Slug         string   `json:"slug"`
	Title        string   `json:"title"`
	Summary      string   `json:"summary"`
	Category     string   `json:"category"`
	Problem      string   `json:"problem"`
	Solution     string   `json:"solution"`
	Deliverables []string `json:"deliverables"`
	Technologies []string `json:"technologies"`
	Featured     bool     `json:"featured"`
	SortOrder    int      `json:"sortOrder"`
	Status       string   `json:"status"`
}

type SiteServiceOut struct {
	SiteServiceInput
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s Service) listSiteServices(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "services t left join service_categories sc on sc.id = t.category_id", "t.title", "coalesce(sc.name, '')", "t.title,t.slug,sc.name", "null::timestamptz")
}

func (s Service) getSiteService(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var v SiteServiceOut
	var del, tech []byte
	err := s.DB.QueryRowContext(r.Context(), `select t.id, t.slug, t.title, t.summary, coalesce(sc.name, ''), coalesce(t.problem, ''), coalesce(t.solution, ''),
		t.deliverables, t.technologies, t.is_featured, t.sort_order, t.status::text, t.updated_at
		from services t left join service_categories sc on sc.id = t.category_id where t.id = $1`, id).
		Scan(&v.ID, &v.Slug, &v.Title, &v.Summary, &v.Category, &v.Problem, &v.Solution, &del, &tech, &v.Featured, &v.SortOrder, &v.Status, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	v.Deliverables, v.Technologies = listOf(del), listOf(tech)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (in *SiteServiceInput) validate() error {
	p := problems{}
	between(p, "title", in.Title, 2, 120, "Enter a title of 2 to 120 characters.")
	if in.Slug == "" {
		in.Slug = slugify(in.Title)
	}
	if !slugRe.MatchString(in.Slug) || len(in.Slug) > 100 {
		p["slug"] = "Use lowercase letters, numbers and hyphens."
	}
	between(p, "summary", in.Summary, 10, 300, "Write a summary of 10 to 300 characters.")
	between(p, "category", in.Category, 2, 60, "Enter a category of 2 to 60 characters.")
	if len(in.Problem) > 1200 {
		p["problem"] = "Keep this under 1200 characters."
	}
	if len(in.Solution) > 1200 {
		p["solution"] = "Keep this under 1200 characters."
	}
	in.Deliverables = names(p, "deliverables", in.Deliverables, 12, 160)
	in.Technologies = names(p, "technologies", in.Technologies, 15, 40)
	sortOrder(p, in.SortOrder)
	statusOf(p, &in.Status)
	// A published service page promises the problem, the solution and what we deliver, so they must exist.
	if in.Status == "published" {
		if len(strings.TrimSpace(in.Problem)) < 10 {
			p["problem"] = "Describe the problem before publishing."
		}
		if len(strings.TrimSpace(in.Solution)) < 10 {
			p["solution"] = "Describe the solution before publishing."
		}
		if len(in.Deliverables) == 0 {
			p["deliverables"] = "List at least one deliverable before publishing."
		}
	}
	return p.err()
}

func (s Service) saveSiteService(w http.ResponseWriter, r *http.Request) {
	var in SiteServiceInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if err := in.validate(); err != nil {
		s.fail(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	creating := r.Method == http.MethodPost
	if !creating && !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	tx, ok := s.begin(w, r)
	if !ok {
		return
	}
	defer tx.Rollback() //nolint:errcheck
	catID, err := upsertNamed(ctx, tx, "service_categories", in.Category, ", sort_order", 1000)
	if err != nil {
		s.fail(w, err)
		return
	}
	prev, prevSlug := "", ""
	if creating {
		err = tx.QueryRowContext(ctx, `insert into services (category_id, slug, title, summary, problem, solution, deliverables, technologies, is_featured, sort_order, status)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::publish_status) returning id`,
			catID, in.Slug, in.Title, in.Summary, nullStr(in.Problem), nullStr(in.Solution), jsonList(in.Deliverables), jsonList(in.Technologies), in.Featured, in.SortOrder, in.Status).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text, slug from services where id = $1 for update`, id).Scan(&prev, &prevSlug); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update services set category_id=$1, slug=$2, title=$3, summary=$4, problem=$5, solution=$6, deliverables=$7, technologies=$8,
			is_featured=$9, sort_order=$10, status=$11::publish_status where id=$12`,
			catID, in.Slug, in.Title, in.Summary, nullStr(in.Problem), nullStr(in.Solution), jsonList(in.Deliverables), jsonList(in.Technologies), in.Featured, in.SortOrder, in.Status, id)
		if err == nil && prevSlug != in.Slug {
			// Industries keep their linked services as addresses inside a list, so carry the rename through or the link would silently break.
			_, err = tx.ExecContext(ctx, `update industries set service_slugs = (
					select coalesce(jsonb_agg(case when x.slug = $1 then $2 else x.slug end order by x.n), '[]'::jsonb)
					  from jsonb_array_elements_text(service_slugs) with ordinality as x(slug, n))
				where service_slugs ? $1`, prevSlug, in.Slug)
		}
	}
	if err != nil {
		if isUnique(err) {
			s.conflict(w)
			return
		}
		s.fail(w, err)
		return
	}
	if err := s.auditSave(ctx, tx, me(r).ID, "service", creating, id, map[string]string{"slug": in.Slug, "status": in.Status, "previousStatus": prev}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}

// ---------- industries ----------

type SiteIndustryInput struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	Summary      string   `json:"summary"`
	Needs        []string `json:"needs"`
	ServiceSlugs []string `json:"serviceSlugs"`
	SortOrder    int      `json:"sortOrder"`
	Status       string   `json:"status"`
}

type SiteIndustryOut struct {
	SiteIndustryInput
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s Service) listSiteIndustries(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "industries t", "t.name", "jsonb_array_length(t.service_slugs)::text || ' services'", "t.name,t.slug", "null::timestamptz")
}

func (s Service) getSiteIndustry(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var v SiteIndustryOut
	var needs, svc []byte
	err := s.DB.QueryRowContext(r.Context(), `select id, slug, name, summary, needs, service_slugs, sort_order, status::text, updated_at from industries where id = $1`, id).
		Scan(&v.ID, &v.Slug, &v.Name, &v.Summary, &needs, &svc, &v.SortOrder, &v.Status, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	v.Needs, v.ServiceSlugs = listOf(needs), listOf(svc)
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (in *SiteIndustryInput) validate() error {
	p := problems{}
	between(p, "name", in.Name, 2, 120, "Enter a name of 2 to 120 characters.")
	if in.Slug == "" {
		in.Slug = slugify(in.Name)
	}
	if !slugRe.MatchString(in.Slug) || len(in.Slug) > 40 {
		p["slug"] = "Use lowercase letters, numbers and hyphens, up to 40 characters."
	}
	between(p, "summary", in.Summary, 5, 300, "Write a summary of 5 to 300 characters.")
	in.Needs = names(p, "needs", in.Needs, 10, 160)
	in.ServiceSlugs = names(p, "serviceSlugs", in.ServiceSlugs, 12, 100)
	for _, sl := range in.ServiceSlugs {
		if !slugRe.MatchString(sl) {
			p["serviceSlugs"] = "Choose services from the list."
		}
	}
	sortOrder(p, in.SortOrder)
	statusOf(p, &in.Status)
	if in.Status == "published" && len(in.Needs) == 0 {
		p["needs"] = "List at least one need before publishing."
	}
	return p.err()
}

func (s Service) saveSiteIndustry(w http.ResponseWriter, r *http.Request) {
	var in SiteIndustryInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if err := in.validate(); err != nil {
		s.fail(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	creating := r.Method == http.MethodPost
	if !creating && !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	tx, ok := s.begin(w, r)
	if !ok {
		return
	}
	defer tx.Rollback() //nolint:errcheck
	// Every linked service must exist, so a typo cannot leave a quiet dead link.
	if len(in.ServiceSlugs) > 0 {
		var found int
		if err := tx.QueryRowContext(ctx, `select count(*) from services where slug = any(select jsonb_array_elements_text($1::jsonb))`, jsonList(in.ServiceSlugs)).Scan(&found); err != nil {
			s.fail(w, err)
			return
		}
		if found != len(in.ServiceSlugs) {
			s.fail(w, invalid("Some services do not exist.", map[string]string{"serviceSlugs": "One of these services does not exist. Choose from the list."}))
			return
		}
	}
	prev := ""
	var err error
	if creating {
		err = tx.QueryRowContext(ctx, `insert into industries (slug, name, summary, needs, service_slugs, sort_order, status) values ($1,$2,$3,$4,$5,$6,$7::publish_status) returning id`,
			in.Slug, in.Name, in.Summary, jsonList(in.Needs), jsonList(in.ServiceSlugs), in.SortOrder, in.Status).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text from industries where id = $1 for update`, id).Scan(&prev); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update industries set slug=$1, name=$2, summary=$3, needs=$4, service_slugs=$5, sort_order=$6, status=$7::publish_status where id=$8`,
			in.Slug, in.Name, in.Summary, jsonList(in.Needs), jsonList(in.ServiceSlugs), in.SortOrder, in.Status, id)
	}
	if err != nil {
		if isUnique(err) {
			s.conflict(w)
			return
		}
		s.fail(w, err)
		return
	}
	if err := s.auditSave(ctx, tx, me(r).ID, "industry", creating, id, map[string]string{"slug": in.Slug, "status": in.Status, "previousStatus": prev}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}

// ---------- FAQs ----------

type SiteFaqInput struct {
	ServiceSlug string `json:"serviceSlug"` // empty means a general question
	Question    string `json:"question"`
	Answer      string `json:"answer"`
	SortOrder   int    `json:"sortOrder"`
	Status      string `json:"status"`
}

type SiteFaqOut struct {
	SiteFaqInput
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s Service) listSiteFaqs(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "(select f.id, coalesce(sv.slug, 'general') as slug, f.question, f.status, f.updated_at from faqs f left join services sv on sv.id = f.service_id) t",
		"t.question", "t.slug", "t.question,t.slug", "null::timestamptz")
}

func (s Service) getSiteFaq(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var v SiteFaqOut
	err := s.DB.QueryRowContext(r.Context(), `select f.id, coalesce(sv.slug, ''), f.question, f.answer, f.sort_order, f.status::text, f.updated_at
		from faqs f left join services sv on sv.id = f.service_id where f.id = $1`, id).
		Scan(&v.ID, &v.ServiceSlug, &v.Question, &v.Answer, &v.SortOrder, &v.Status, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (in *SiteFaqInput) validate() error {
	p := problems{}
	between(p, "question", in.Question, 5, 200, "Write a question of 5 to 200 characters.")
	between(p, "answer", in.Answer, 5, 2000, "Write an answer of 5 to 2000 characters.")
	if in.ServiceSlug != "" && (!slugRe.MatchString(in.ServiceSlug) || len(in.ServiceSlug) > 100) {
		p["serviceSlug"] = "Choose a service from the list, or leave it empty for a general question."
	}
	sortOrder(p, in.SortOrder)
	statusOf(p, &in.Status)
	return p.err()
}

func (s Service) saveSiteFaq(w http.ResponseWriter, r *http.Request) {
	var in SiteFaqInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if err := in.validate(); err != nil {
		s.fail(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	creating := r.Method == http.MethodPost
	if !creating && !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	tx, ok := s.begin(w, r)
	if !ok {
		return
	}
	defer tx.Rollback() //nolint:errcheck
	var serviceID any
	if in.ServiceSlug != "" {
		var sid string
		if err := tx.QueryRowContext(ctx, `select id from services where slug = $1`, in.ServiceSlug).Scan(&sid); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, invalid("That service does not exist.", map[string]string{"serviceSlug": "That service does not exist. Choose from the list."}))
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		serviceID = sid
	}
	prev := ""
	var err error
	if creating {
		err = tx.QueryRowContext(ctx, `insert into faqs (service_id, question, answer, sort_order, status) values ($1,$2,$3,$4,$5::publish_status) returning id`,
			serviceID, in.Question, in.Answer, in.SortOrder, in.Status).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text from faqs where id = $1 for update`, id).Scan(&prev); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update faqs set service_id=$1, question=$2, answer=$3, sort_order=$4, status=$5::publish_status where id=$6`,
			serviceID, in.Question, in.Answer, in.SortOrder, in.Status, id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	scope := in.ServiceSlug
	if scope == "" {
		scope = "general"
	}
	if err := s.auditSave(ctx, tx, me(r).ID, "faq", creating, id, map[string]string{"scope": scope, "status": in.Status, "previousStatus": prev}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}

// ---------- technologies ----------

type SiteTechInput struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	SortOrder int    `json:"sortOrder"`
	Status    string `json:"status"`
}

type SiteTechOut struct {
	SiteTechInput
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s Service) listSiteTechnologies(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "technologies t", "t.name", "t.category", "t.name,t.slug,t.category", "null::timestamptz")
}

func (s Service) getSiteTechnology(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var v SiteTechOut
	err := s.DB.QueryRowContext(r.Context(), `select id, slug, name, category, sort_order, status::text, updated_at from technologies where id = $1`, id).
		Scan(&v.ID, &v.Slug, &v.Name, &v.Category, &v.SortOrder, &v.Status, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: v})
}

func (in *SiteTechInput) validate() error {
	p := problems{}
	between(p, "name", in.Name, 1, 60, "Enter a name of 1 to 60 characters.")
	if slugify(in.Name) == "" {
		p["name"] = "Use at least one letter or number in the name."
	}
	between(p, "category", in.Category, 2, 40, "Enter a group of 2 to 40 characters, for example Frontend.")
	sortOrder(p, in.SortOrder)
	statusOf(p, &in.Status)
	return p.err()
}

func (s Service) saveSiteTechnology(w http.ResponseWriter, r *http.Request) {
	var in SiteTechInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	in.Name, in.Category = strings.TrimSpace(in.Name), strings.TrimSpace(in.Category)
	if err := in.validate(); err != nil {
		s.fail(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	creating := r.Method == http.MethodPost
	if !creating && !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	tx, ok := s.begin(w, r)
	if !ok {
		return
	}
	defer tx.Rollback() //nolint:errcheck
	slug := slugify(in.Name)
	prev := ""
	var err error
	if creating {
		err = tx.QueryRowContext(ctx, `insert into technologies (slug, name, category, sort_order, status) values ($1,$2,$3,$4,$5::publish_status) returning id`,
			slug, in.Name, in.Category, in.SortOrder, in.Status).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text from technologies where id = $1 for update`, id).Scan(&prev); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update technologies set slug=$1, name=$2, category=$3, sort_order=$4, status=$5::publish_status where id=$6`,
			slug, in.Name, in.Category, in.SortOrder, in.Status, id)
	}
	if err != nil {
		if isUnique(err) {
			s.fail(w, httpErr{status: http.StatusConflict, code: "name_taken", msg: "That technology is already in the catalogue.", fields: map[string]string{"name": "Already in the catalogue."}})
			return
		}
		s.fail(w, err)
		return
	}
	if err := s.auditSave(ctx, tx, me(r).ID, "technology", creating, id, map[string]string{"slug": slug, "status": in.Status, "previousStatus": prev}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}
