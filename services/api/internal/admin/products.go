package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

type ProductInput struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	LogoURL      string   `json:"logoUrl"`
	Category     string   `json:"category"`
	IndustrySlug string   `json:"industrySlug"`
	Problem      string   `json:"problem"`
	Features     []string `json:"features"`
	TechStack    []string `json:"techStack"`
	Images       []Image  `json:"images"`
	Stage        string   `json:"stage"`
	Ownership    string   `json:"ownership"`
	WebsiteURL   string   `json:"websiteUrl"`
	DemoURL      string   `json:"demoUrl"`
	Status       string   `json:"status"`
}

type ProductOut struct {
	ProductInput
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s Service) listProducts(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "products t", "t.name", "t.stage::text", "t.name,t.slug,t.category", "null::timestamptz")
}

func (s Service) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var p ProductOut
	var feats, tech, imgs []byte
	err := s.DB.QueryRowContext(r.Context(), `select id, slug, name, coalesce(logo_url,''), category, coalesce(industry_slug,''), coalesce(problem,''), features, tech_stack, images,
		stage::text, ownership::text, coalesce(website_url,''), coalesce(demo_url,''), status::text, updated_at from products where id = $1`, id).
		Scan(&p.ID, &p.Slug, &p.Name, &p.LogoURL, &p.Category, &p.IndustrySlug, &p.Problem, &feats, &tech, &imgs, &p.Stage, &p.Ownership, &p.WebsiteURL, &p.DemoURL, &p.Status, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	_ = json.Unmarshal(feats, &p.Features)
	_ = json.Unmarshal(tech, &p.TechStack)
	_ = json.Unmarshal(imgs, &p.Images)
	if p.Features == nil {
		p.Features = []string{}
	}
	if p.TechStack == nil {
		p.TechStack = []string{}
	}
	if p.Images == nil {
		p.Images = []Image{}
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: p})
}

func (in *ProductInput) validate() error {
	p := problems{}
	between(p, "name", in.Name, 2, 120, "Enter a name of 2 to 120 characters.")
	if in.Slug == "" {
		in.Slug = slugify(in.Name)
	}
	if !slugRe.MatchString(in.Slug) || len(in.Slug) > 100 {
		p["slug"] = "Use lowercase letters, numbers and hyphens."
	}
	between(p, "category", in.Category, 2, 60, "Enter a category of 2 to 60 characters.")
	if in.Status == "" {
		in.Status = "draft"
	}
	if !pubStatuses[in.Status] || in.Status == "scheduled" {
		p["status"] = "Choose draft, published or archived."
	}
	if in.Stage == "" {
		in.Stage = "concept"
	}
	if !stages[in.Stage] {
		p["stage"] = "Choose concept, prototype, beta or live."
	}
	if in.Ownership == "" {
		in.Ownership = "owned"
	}
	if !ownerships[in.Ownership] {
		p["ownership"] = "Say who owns this: PriMus, a client, an experiment or a third party."
	}
	if in.IndustrySlug != "" && (!slugRe.MatchString(in.IndustrySlug) || len(in.IndustrySlug) > 40) {
		p["industrySlug"] = "Use lowercase letters, numbers and hyphens."
	}
	if len(in.Problem) > 3000 {
		p["problem"] = "Keep this under 3000 characters."
	}
	if in.Status == "published" && len(strings.TrimSpace(in.Problem)) < 10 {
		p["problem"] = "Describe the problem it solves before publishing."
	}
	// A product marked Live needs somewhere visitors can actually go.
	if in.Stage == "live" && in.Status == "published" && in.WebsiteURL == "" && in.DemoURL == "" {
		p["websiteUrl"] = "A live product needs a website or demo link."
	}
	pictureURL(p, "logoUrl", in.LogoURL)
	httpURL(p, "websiteUrl", in.WebsiteURL, false)
	httpURL(p, "demoUrl", in.DemoURL, false)
	checkImages(p, in.Images)
	in.Features = names(p, "features", in.Features, 12, 120)
	in.TechStack = names(p, "techStack", in.TechStack, 15, 40)
	return p.err()
}

func (s Service) saveProduct(w http.ResponseWriter, r *http.Request) {
	var in ProductInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if err := in.validate(); err != nil {
		s.fail(w, err)
		return
	}
	user := me(r)
	id := chi.URLParam(r, "id")
	creating := r.Method == http.MethodPost
	if !creating && !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	feats, _ := json.Marshal(append([]string{}, in.Features...))
	tech, _ := json.Marshal(append([]string{}, in.TechStack...))
	imgs, _ := json.Marshal(append([]Image{}, in.Images...))

	prev := ""
	if creating {
		err = tx.QueryRowContext(ctx, `insert into products (slug, name, logo_url, category, industry_slug, problem, features, tech_stack, images, stage, ownership, website_url, demo_url, status)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::product_stage,$11::product_ownership,$12,$13,$14::publish_status) returning id`,
			in.Slug, in.Name, nullStr(in.LogoURL), in.Category, nullStr(in.IndustrySlug), nullStr(in.Problem), feats, tech, imgs, in.Stage, in.Ownership, nullStr(in.WebsiteURL), nullStr(in.DemoURL), in.Status).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text from products where id = $1 for update`, id).Scan(&prev); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update products set slug=$1, name=$2, logo_url=$3, category=$4, industry_slug=$5, problem=$6, features=$7, tech_stack=$8, images=$9, stage=$10::product_stage, ownership=$11::product_ownership, website_url=$12, demo_url=$13, status=$14::publish_status where id=$15`,
			in.Slug, in.Name, nullStr(in.LogoURL), in.Category, nullStr(in.IndustrySlug), nullStr(in.Problem), feats, tech, imgs, in.Stage, in.Ownership, nullStr(in.WebsiteURL), nullStr(in.DemoURL), in.Status, id)
	}
	if err != nil {
		if isUnique(err) {
			s.conflict(w)
			return
		}
		s.fail(w, err)
		return
	}
	action := "product.updated"
	if creating {
		action = "product.created"
	}
	if err := audit(ctx, tx, user.ID, action, "product", id, map[string]string{"slug": in.Slug, "status": in.Status, "previousStatus": prev}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}
