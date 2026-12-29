package admin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/httpx"
)

var (
	pubStatuses = map[string]bool{"draft": true, "scheduled": true, "published": true, "archived": true}
	designation = map[string]bool{"client": true, "internal_product": true, "demonstration": true}
	stages      = map[string]bool{"concept": true, "prototype": true, "beta": true, "live": true}
	ownerships  = map[string]bool{"owned": true, "client": true, "experimental": true, "third_party": true}
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
)

func (s Service) contentRoutes(r chi.Router) {
	r.Get("/articles", s.listArticles)
	r.Post("/articles", s.saveArticle)
	r.Get("/articles/{id}", s.getArticle)
	r.Put("/articles/{id}", s.saveArticle)

	r.Get("/projects", s.listProjects)
	r.Post("/projects", s.saveProject)
	r.Get("/projects/{id}", s.getProject)
	r.Put("/projects/{id}", s.saveProject)

	r.Get("/products", s.listProducts)
	r.Post("/products", s.saveProduct)
	r.Get("/products/{id}", s.getProduct)
	r.Put("/products/{id}", s.saveProduct)

	s.siteContentRoutes(r)
}

func slugify(s string) string {
	s = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	return s
}

// ---------- validation helpers ----------

type problems map[string]string

func (p problems) err() error {
	if len(p) == 0 {
		return nil
	}
	return invalid("Some fields need attention.", p)
}

func between(p problems, field, v string, min, max int, msg string) {
	if n := len(strings.TrimSpace(v)); n < min || n > max {
		p[field] = msg
	}
}

func httpURL(p problems, field, v string, https bool) {
	if v == "" {
		return
	}
	u, err := url.Parse(v)
	ok := err == nil && u.Host != "" && (u.Scheme == "https" || (!https && u.Scheme == "http")) && len(v) <= 500
	if !ok {
		p[field] = "Enter a full link starting with https://"
	}
}

// mediaPathRe matches the address of a picture in the library, e.g. /media/0f8e... (what the library gives staff to paste).
var mediaPathRe = regexp.MustCompile(`^/media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// pictureURL accepts a full https link or a picture from the library.
func pictureURL(p problems, field, v string) {
	if v == "" || mediaPathRe.MatchString(v) {
		return
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(v) > 500 {
		p[field] = "Use a picture from the library, or a full link starting with https://"
	}
}

type Image struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
}

func checkImages(p problems, imgs []Image) {
	if len(imgs) > 8 {
		p["images"] = "Add at most 8 images."
		return
	}
	for _, i := range imgs {
		if bad := (problems{}); true {
			pictureURL(bad, "images", i.URL)
			if bad["images"] != "" {
				p["images"] = "Each image must be a picture from the library or a link starting with https://"
			}
		}
		if n := len(strings.TrimSpace(i.Alt)); n < 3 || n > 200 {
			p["images"] = "Every image needs a description (alt text) of 3 to 200 characters."
		}
	}
}

func names(p problems, field string, v []string, maxItems, maxLen int) []string {
	if len(v) > maxItems {
		p[field] = fmt.Sprintf("Add at most %d items.", maxItems)
		return nil
	}
	out := make([]string, 0, len(v))
	seen := map[string]bool{}
	for _, x := range v {
		x = strings.TrimSpace(x)
		if x == "" || seen[strings.ToLower(x)] {
			continue
		}
		if len(x) > maxLen {
			p[field] = fmt.Sprintf("Keep each item under %d characters.", maxLen)
			return nil
		}
		seen[strings.ToLower(x)] = true
		out = append(out, x)
	}
	return out
}

func isUnique(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "23505"
}

func (s Service) idParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return "", false
	}
	return id, true
}

type listRow struct {
	ID        string     `json:"id"`
	Slug      string     `json:"slug"`
	Title     string     `json:"title"`
	Status    string     `json:"status"`
	Extra     string     `json:"extra"`
	PublishAt *time.Time `json:"publishAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

func (s Service) list(w http.ResponseWriter, r *http.Request, from, titleCol, extraCol, searchCols, publishCol string) {
	q := &qb{}
	if st := r.URL.Query().Get("status"); st != "" {
		if !pubStatuses[st] {
			s.fail(w, invalid("Unknown status.", map[string]string{"status": "Unknown status."}))
			return
		}
		q.add("t.status::text = ?", st)
	}
	if t := strings.TrimSpace(r.URL.Query().Get("q")); t != "" {
		if len(t) > 100 {
			t = t[:100]
		}
		q.args = append(q.args, "%"+likeEscape(t)+"%")
		n := len(q.args)
		parts := []string{}
		for _, c := range strings.Split(searchCols, ",") {
			parts = append(parts, fmt.Sprintf(`%s ilike $%d escape '\'`, c, n))
		}
		q.where = append(q.where, "("+strings.Join(parts, " or ")+")")
	}
	page, size := paging(r)
	var total int
	if err := s.DB.QueryRowContext(r.Context(), "select count(*) from "+from+" where "+q.clause(), q.args...).Scan(&total); err != nil {
		s.fail(w, err)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), fmt.Sprintf("select t.id, t.slug, %s, t.status::text, %s, %s, t.updated_at from %s where %s order by t.updated_at desc, t.id limit %d offset %d",
		titleCol, extraCol, publishCol, from, q.clause(), size, (page-1)*size), q.args...)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	out := []listRow{}
	for rows.Next() {
		var x listRow
		if err := rows.Scan(&x.ID, &x.Slug, &x.Title, &x.Status, &x.Extra, &x.PublishAt, &x.UpdatedAt); err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, x)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out, Meta: pageMeta{page, size, total}})
}

func (s Service) conflict(w http.ResponseWriter) {
	s.fail(w, httpErr{status: http.StatusConflict, code: "slug_taken", msg: "That web address is already used. Choose another.", fields: map[string]string{"slug": "Already in use."}})
}

func (s Service) saved(w http.ResponseWriter, created bool, id string) {
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	httpx.JSON(w, code, httpx.Envelope{Data: map[string]string{"id": id}})
}

// upsertNamed inserts a name into a lookup table keyed by slug and returns its id.
func upsertNamed(ctx context.Context, tx *sql.Tx, table, name string, extraCols string, extraVals ...any) (string, error) {
	var id string
	args := append([]any{slugify(name), name}, extraVals...)
	q := fmt.Sprintf("insert into %s (slug, name%s) values ($1, $2%s) on conflict (slug) do update set name = excluded.name returning id", table, extraCols, placeholders(len(extraVals)))
	err := tx.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func placeholders(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += fmt.Sprintf(", $%d", i+3)
	}
	return s
}

func me(r *http.Request) auth.User { u, _ := auth.FromContext(r.Context()); return u }
