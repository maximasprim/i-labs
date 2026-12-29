package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

type ArticleInput struct {
	Slug            string     `json:"slug"`
	Title           string     `json:"title"`
	Excerpt         string     `json:"excerpt"`
	BodyMD          string     `json:"bodyMd"`
	CategoryName    string     `json:"categoryName"`
	Tags            []string   `json:"tags"`
	Status          string     `json:"status"`
	PublishAt       *time.Time `json:"publishAt"`
	CanonicalURL    string     `json:"canonicalUrl"`
	MetaDescription string     `json:"metaDescription"`
	ReadingMinutes  *int       `json:"readingMinutes"`
}

type ArticleOut struct {
	ArticleInput
	ID         string    `json:"id"`
	AuthorName string    `json:"authorName"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (s Service) listArticles(w http.ResponseWriter, r *http.Request) {
	s.list(w, r, "articles t left join article_categories c on c.id = t.category_id", "t.title", "coalesce(c.name,'')", "t.title,t.slug", "t.publish_at")
}

func (s Service) getArticle(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idParam(w, r)
	if !ok {
		return
	}
	var a ArticleOut
	var tags []byte
	var rm sql.NullInt32
	err := s.DB.QueryRowContext(r.Context(), `select a.id, a.slug, a.title, coalesce(a.excerpt,''), a.body_md, coalesce(c.name,''), a.status::text, a.publish_at,
		coalesce(a.canonical_url,''), coalesce(a.meta_description,''), a.reading_minutes, coalesce(au.name,''), a.updated_at,
		coalesce((select json_agg(t.name order by t.name) from article_tag_links l join article_tags t on t.id = l.tag_id where l.article_id = a.id), '[]'::json)
		from articles a left join article_categories c on c.id = a.category_id left join authors au on au.id = a.author_id where a.id = $1`, id).
		Scan(&a.ID, &a.Slug, &a.Title, &a.Excerpt, &a.BodyMD, &a.CategoryName, &a.Status, &a.PublishAt, &a.CanonicalURL, &a.MetaDescription, &rm, &a.AuthorName, &a.UpdatedAt, &tags)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if rm.Valid {
		v := int(rm.Int32)
		a.ReadingMinutes = &v
	}
	_ = json.Unmarshal(tags, &a.Tags)
	if a.Tags == nil {
		a.Tags = []string{}
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: a})
}

func (in *ArticleInput) validate() error {
	p := problems{}
	between(p, "title", in.Title, 3, 200, "Enter a title of 3 to 200 characters.")
	if in.Slug == "" {
		in.Slug = slugify(in.Title)
	}
	if !slugRe.MatchString(in.Slug) || len(in.Slug) > 100 {
		p["slug"] = "Use lowercase letters, numbers and hyphens."
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	if !pubStatuses[in.Status] {
		p["status"] = "Choose draft, scheduled, published or archived."
	}
	if len(in.Excerpt) > 500 {
		p["excerpt"] = "Keep the excerpt under 500 characters."
	}
	if len(in.BodyMD) > 100000 {
		p["bodyMd"] = "The article is too long."
	}
	if (in.Status == "published" || in.Status == "scheduled") && len(trim(in.BodyMD)) < 20 {
		p["bodyMd"] = "Write the article before publishing it."
	}
	if in.Status == "scheduled" && in.PublishAt == nil {
		p["publishAt"] = "Choose when it should go live."
	}
	if len(in.CategoryName) > 60 {
		p["categoryName"] = "Keep the category under 60 characters."
	}
	if in.CategoryName != "" && slugify(in.CategoryName) == "" {
		p["categoryName"] = "Use letters or numbers in the category."
	}
	in.Tags = names(p, "tags", in.Tags, 10, 40)
	for _, t := range in.Tags {
		if slugify(t) == "" {
			p["tags"] = "Tags need letters or numbers."
		}
	}
	httpURL(p, "canonicalUrl", in.CanonicalURL, true)
	if len(in.MetaDescription) > 200 {
		p["metaDescription"] = "Keep the description under 200 characters."
	}
	if in.ReadingMinutes != nil && (*in.ReadingMinutes < 1 || *in.ReadingMinutes > 120) {
		p["readingMinutes"] = "Use a number from 1 to 120, or leave blank to calculate it."
	}
	return p.err()
}

func trim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t' || s[0] == '\r') {
		s = s[1:]
	}
	return s
}

func (s Service) saveArticle(w http.ResponseWriter, r *http.Request) {
	var in ArticleInput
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

	var catID any
	if in.CategoryName != "" {
		cid, err := upsertNamed(ctx, tx, "article_categories", in.CategoryName, "")
		if err != nil {
			s.fail(w, err)
			return
		}
		catID = cid
	}
	var publishAt any
	if in.PublishAt != nil {
		publishAt = in.PublishAt.UTC()
	}
	var rm any
	if in.ReadingMinutes != nil {
		rm = *in.ReadingMinutes
	}

	prevStatus := ""
	if creating {
		var authorID string
		if err := tx.QueryRowContext(ctx, `insert into authors (profile_id, slug, name) values ($1, $2, $3)
			on conflict (profile_id) where profile_id is not null do update set name = excluded.name returning id`, user.ID, "staff-"+user.ID[:8], user.Name).Scan(&authorID); err != nil {
			s.fail(w, err)
			return
		}
		err = tx.QueryRowContext(ctx, `insert into articles (slug, title, excerpt, body_md, author_id, category_id, reading_minutes, canonical_url, meta_description, status, publish_at)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::publish_status,$11) returning id`,
			in.Slug, in.Title, nullStr(in.Excerpt), in.BodyMD, authorID, catID, rm, nullStr(in.CanonicalURL), nullStr(in.MetaDescription), in.Status, publishAt).Scan(&id)
	} else {
		if err := tx.QueryRowContext(ctx, `select status::text from articles where id = $1 for update`, id).Scan(&prevStatus); errors.Is(err, sql.ErrNoRows) {
			s.fail(w, notFound())
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		_, err = tx.ExecContext(ctx, `update articles set slug=$1, title=$2, excerpt=$3, body_md=$4, category_id=$5, reading_minutes=$6, canonical_url=$7, meta_description=$8, status=$9::publish_status, publish_at=$10 where id=$11`,
			in.Slug, in.Title, nullStr(in.Excerpt), in.BodyMD, catID, rm, nullStr(in.CanonicalURL), nullStr(in.MetaDescription), in.Status, publishAt, id)
	}
	if err != nil {
		if isUnique(err) {
			s.conflict(w)
			return
		}
		s.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `delete from article_tag_links where article_id = $1`, id); err != nil {
		s.fail(w, err)
		return
	}
	for _, t := range in.Tags {
		tid, err := upsertNamed(ctx, tx, "article_tags", t, "")
		if err != nil {
			s.fail(w, err)
			return
		}
		if _, err := tx.ExecContext(ctx, `insert into article_tag_links (article_id, tag_id) values ($1,$2) on conflict do nothing`, id, tid); err != nil {
			s.fail(w, err)
			return
		}
	}
	action := "article.updated"
	if creating {
		action = "article.created"
	}
	if err := audit(ctx, tx, user.ID, action, "article", id, map[string]string{"slug": in.Slug, "status": in.Status, "previousStatus": prevStatus}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	s.saved(w, creating, id)
}
