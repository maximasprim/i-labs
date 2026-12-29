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

type ProjectInput struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	Designation  string   `json:"designation"`
	IndustrySlug string   `json:"industrySlug"`
	SolutionType string   `json:"solutionType"`
	Challenge    string   `json:"challenge"`
	Solution     string   `json:"solution"`
	Results      string   `json:"results"`
	ExternalURL  string   `json:"externalUrl"`
	Images       []Image  `json:"images"`
	Technologies []string `json:"technologies"`
	Status       string   `json:"status"`
}

type ProjectOut struct {
	ProjectInput
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s Service) listProjects(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "projects t", "t.name", "t.designation", "t.name,t.slug", "null::timestamptz")
}

func (s Service) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var p ProjectOut
	var imgs, techs []byte
	err := s.DB.QueryRowContext(r.Context(), `select p.id, p.slug, p.name, p.designation, coalesce(p.industry_slug,''), coalesce(p.solution_type,''), coalesce(p.challenge,''), coalesce(p.solution,''),
		coalesce(p.results,''), coalesce(p.external_url,''), p.images, p.status::text, p.updated_at,
		coalesce((select json_agg(t.name order by t.name) from project_technologies pt join technologies t on t.id = pt.technology_id where pt.project_id = p.id), '[]'::json)
		from projects p where p.id = $1`, id).
		Scan(&p.ID, &p.Slug, &p.Name, &p.Designation, &p.IndustrySlug, &p.SolutionType, &p.Challenge, &p.Solution, &p.Results, &p.ExternalURL, &imgs, &p.Status, &p.UpdatedAt, &techs)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	_ = json.Unmarshal(imgs, &p.Images)
	_ = json.Unmarshal(techs, &p.Technologies)
	if p.Images == nil {
		p.Images = []Image{}
	}
	if p.Technologies == nil {
		p.Technologies = []string{}
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: p})
}

func (in *ProjectInput) validate() error {
	p := problems{}
	between(p, "name", in.Name, 2, 160, "Enter a name of 2 to 160 characters.")
	if in.Slug == "" {
		in.Slug = slugify(in.Name)
	}
	if !slugRe.MatchString(in.Slug) || len(in.Slug) > 100 {
		p["slug"] = "Use lowercase letters, numbers and hyphens."
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	if !pubStatuses[in.Status] || in.Status == "scheduled" {
		p["status"] = "Choose draft, published or archived."
	}
	if !designation[in.Designation] {
		p["designation"] = "Say whether this is a client project, an internal product or a demonstration."
	}
	// These values drive public filters, so they must be slug-shaped.
	for f, v := range map[string]string{"industrySlug": in.IndustrySlug, "solutionType": in.SolutionType} {
		if v != "" && (!slugRe.MatchString(v) || len(v) > 40) {
			p[f] = "Use lowercase letters, numbers and hyphens."
		}
	}
	for f, v := range map[string]string{"challenge": in.Challenge, "solution": in.Solution, "results": in.Results} {
		if len(v) > 5000 {
			p[f] = "Keep this under 5000 characters."
		}
	}
	if in.Status == "published" && (len(strings.TrimSpace(in.Challenge)) < 10 || len(strings.TrimSpace(in.Solution)) < 10) {
		p["challenge"] = "Describe the challenge and the solution before publishing."
	}
	httpURL(p, "externalUrl", in.ExternalURL, false)
	checkImages(p, in.Images)
	in.Technologies = names(p, "technologies", in.Technologies, 15, 40)
	for _, t := range in.Technologies {
		if slugify(t) == "" {
			p["technologies"] = "Technology names need letters or numbers."
		}
	}
	return p.err()
}

func (s Service) saveProject(w http.ResponseWriter, r *http.Request) {
	var in ProjectInput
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
	imgs, _ := json.Marshal(append([]Image{}, in.Images...))

	prev := ""
	if creating {
		err = tx.QueryRowContext(ctx, `insert into projects (slug, name, designation, industry_slug, solution_type, challenge, solution, results, external_url, images, status)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::publish_status) returning id`,
			in.Slug, in.Name, in.Designation, nullStr(in.IndustrySlug), nullStr(in.SolutionType), nullStr(in.Challenge), nullStr(in.Solution), nullStr(in.Results), nullStr(in.ExternalURL), imgs, in.Status).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text from projects where id = $1 for update`, id).Scan(&prev); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update projects set slug=$1, name=$2, designation=$3, industry_slug=$4, solution_type=$5, challenge=$6, solution=$7, results=$8, external_url=$9, images=$10, status=$11::publish_status where id=$12`,
			in.Slug, in.Name, in.Designation, nullStr(in.IndustrySlug), nullStr(in.SolutionType), nullStr(in.Challenge), nullStr(in.Solution), nullStr(in.Results), nullStr(in.ExternalURL), imgs, in.Status, id)
	}
	if err != nil {
		if isUnique(err) {
			s.conflict(w)
			return
		}
		s.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `delete from project_technologies where project_id = $1`, id); err != nil {
		s.fail(w, err)
		return
	}
	for _, t := range in.Technologies {
		tid, err := upsertNamed(ctx, tx, "technologies", t, ", category", "general")
		if err != nil {
			s.fail(w, err)
			return
		}
		if _, err := tx.ExecContext(ctx, `insert into project_technologies (project_id, technology_id) values ($1,$2) on conflict do nothing`, id, tid); err != nil {
			s.fail(w, err)
			return
		}
	}
	action := "project.updated"
	if creating {
		action = "project.created"
	}
	if err := audit(ctx, tx, user.ID, action, "project", id, map[string]string{"slug": in.Slug, "status": in.Status, "previousStatus": prev}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}
