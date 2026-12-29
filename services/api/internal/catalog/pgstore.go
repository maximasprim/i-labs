package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lib/pq"
)

type PGStore struct{ DB *sql.DB }

const articleVisible = `((a.status = 'published' and (a.publish_at is null or a.publish_at <= now()))
	or (a.status = 'scheduled' and a.publish_at is not null and a.publish_at <= now()))`

// query builder: add("col = ?", v) appends a condition with the right $n placeholder.
type qb struct {
	where []string
	args  []any
}

func (q *qb) add(cond string, v any) {
	q.args = append(q.args, v)
	q.where = append(q.where, strings.Replace(cond, "?", fmt.Sprintf("$%d", len(q.args)), 1))
}
func (q *qb) clause() string { return strings.Join(q.where, " and ") }

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (p Page) limitOffset() (int, int) { return p.PageSize, (p.Page - 1) * p.PageSize }

func jsonStrings(b []byte) []string {
	var out []string
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = []string{}
	}
	return out
}
func jsonImages(b []byte) []Image {
	var out []Image
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = []Image{}
	}
	return out
}

// ---------- projects ----------

const projectCols = `p.slug, p.name, p.designation, coalesce(p.industry_slug,''), coalesce(p.solution_type,''),
	coalesce(p.challenge,''), coalesce(p.solution,''), coalesce(p.results,''), coalesce(p.external_url,''), p.images,
	coalesce((select array_agg(t.name order by t.name) from project_technologies pt join technologies t on t.id = pt.technology_id
	          where pt.project_id = p.id), '{}'), p.updated_at`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var images []byte
	var techs []string
	err := sc.Scan(&p.Slug, &p.Name, &p.Designation, &p.IndustrySlug, &p.SolutionType, &p.Challenge, &p.Solution,
		&p.Results, &p.ExternalURL, &images, pq.Array(&techs), &p.UpdatedAt)
	p.Images, p.Technologies = jsonImages(images), techs
	if p.Technologies == nil {
		p.Technologies = []string{}
	}
	return p, err
}

func (s PGStore) ListProjects(ctx context.Context, f ProjectFilter) ([]Project, int, error) {
	q := &qb{}
	q.add("p.status = ?", "published")
	if f.Industry != "" {
		q.add("p.industry_slug = ?", f.Industry)
	}
	if f.Type != "" {
		q.add("p.solution_type = ?", f.Type)
	}
	if f.Tech != "" {
		q.add(`exists (select 1 from project_technologies pt join technologies t on t.id = pt.technology_id
		        where pt.project_id = p.id and t.slug = ?)`, f.Tech)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "select count(*) from projects p where "+q.clause(), q.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	lim, off := f.limitOffset()
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf("select %s from projects p where %s order by p.updated_at desc, p.slug limit %d offset %d", projectCols, q.clause(), lim, off), q.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (s PGStore) GetProject(ctx context.Context, slug string) (*Project, error) {
	p, err := scanProject(s.DB.QueryRowContext(ctx, "select "+projectCols+" from projects p where p.slug = $1 and p.status = 'published'", slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s PGStore) strings(ctx context.Context, query string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s PGStore) facets(ctx context.Context, query string) ([]Facet, error) {
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Facet{}
	for rows.Next() {
		var f Facet
		if err := rows.Scan(&f.Slug, &f.Name); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s PGStore) ProjectFacets(ctx context.Context) (ProjectFacets, error) {
	var f ProjectFacets
	var err error
	if f.Industries, err = s.strings(ctx, `select distinct industry_slug from projects where status='published' and industry_slug is not null order by 1`); err != nil {
		return f, err
	}
	if f.Types, err = s.strings(ctx, `select distinct solution_type from projects where status='published' and solution_type is not null order by 1`); err != nil {
		return f, err
	}
	f.Technologies, err = s.facets(ctx, `select distinct t.slug, t.name from technologies t
		join project_technologies pt on pt.technology_id = t.id
		join projects p on p.id = pt.project_id and p.status = 'published' order by t.name`)
	return f, err
}

// ---------- products ----------

const productCols = `p.slug, p.name, coalesce(p.logo_url,''), p.category, coalesce(p.industry_slug,''), coalesce(p.problem,''),
	p.features, p.tech_stack, p.images, p.stage::text, p.ownership::text, coalesce(p.website_url,''), coalesce(p.demo_url,''), p.updated_at`

func scanProduct(sc interface{ Scan(...any) error }) (Product, error) {
	var p Product
	var feats, tech, imgs []byte
	err := sc.Scan(&p.Slug, &p.Name, &p.LogoURL, &p.Category, &p.IndustrySlug, &p.Problem, &feats, &tech, &imgs,
		&p.Stage, &p.Ownership, &p.WebsiteURL, &p.DemoURL, &p.UpdatedAt)
	p.Features, p.TechStack, p.Images = jsonStrings(feats), jsonStrings(tech), jsonImages(imgs)
	return p, err
}

func (s PGStore) ListProducts(ctx context.Context, f ProductFilter) ([]Product, int, error) {
	q := &qb{}
	q.add("p.status = ?", "published")
	if f.Category != "" {
		q.add("p.category = ?", f.Category)
	}
	if f.Stage != "" {
		q.add("p.stage::text = ?", f.Stage)
	}
	if f.Ownership != "" {
		q.add("p.ownership::text = ?", f.Ownership)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "select count(*) from products p where "+q.clause(), q.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	lim, off := f.limitOffset()
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf("select %s from products p where %s order by p.updated_at desc, p.slug limit %d offset %d", productCols, q.clause(), lim, off), q.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (s PGStore) GetProduct(ctx context.Context, slug string) (*Product, error) {
	p, err := scanProduct(s.DB.QueryRowContext(ctx, "select "+productCols+" from products p where p.slug = $1 and p.status = 'published'", slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	links := func(query string) ([]Link, error) {
		rows, err := s.DB.QueryContext(ctx, query, slug)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []Link
		for rows.Next() {
			var l Link
			if err := rows.Scan(&l.Slug, &l.Title); err != nil {
				return nil, err
			}
			out = append(out, l)
		}
		return out, rows.Err()
	}
	if p.RelatedProjects, err = links(`select j.slug, j.name from product_projects pp
		join products p on p.id = pp.product_id join projects j on j.id = pp.project_id
		where p.slug = $1 and j.status = 'published' order by j.name`); err != nil {
		return nil, err
	}
	if p.RelatedArticles, err = links(`select a.slug, a.title from product_articles pa
		join products p on p.id = pa.product_id join articles a on a.id = pa.article_id
		where p.slug = $1 and ` + articleVisible + ` order by a.title`); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s PGStore) ProductFacets(ctx context.Context) (ProductFacets, error) {
	var f ProductFacets
	var err error
	if f.Categories, err = s.strings(ctx, `select distinct category from products where status='published' order by 1`); err != nil {
		return f, err
	}
	if f.Stages, err = s.strings(ctx, `select distinct stage::text from products where status='published' order by 1`); err != nil {
		return f, err
	}
	f.Ownerships, err = s.strings(ctx, `select distinct ownership::text from products where status='published' order by 1`)
	return f, err
}

// ---------- articles ----------

const articleCols = `a.slug, a.title, coalesce(a.excerpt,''), coalesce(au.name,''), coalesce(au.bio,''),
	coalesce(c.slug,''), coalesce(c.name,''),
	coalesce((select array_agg(t.name order by t.name) from article_tag_links l join article_tags t on t.id = l.tag_id where l.article_id = a.id), '{}'),
	coalesce(a.reading_minutes, greatest(1, ceil(coalesce(array_length(regexp_split_to_array(trim(a.body_md), '\s+'), 1), 0) / 200.0)::int)),
	coalesce(a.canonical_url,''), coalesce(a.meta_description,''), coalesce(a.publish_at, a.created_at), a.updated_at`

const articleFrom = ` from articles a left join authors au on au.id = a.author_id left join article_categories c on c.id = a.category_id `

func scanArticle(sc interface{ Scan(...any) error }, withBody bool) (Article, error) {
	var a Article
	var tags []string
	var body string
	dest := []any{&a.Slug, &a.Title, &a.Excerpt, &a.AuthorName, &a.AuthorBio, &a.CategorySlug, &a.CategoryName,
		pq.Array(&tags), &a.ReadingMinutes, &a.CanonicalURL, &a.MetaDescription, &a.PublishedAt, &a.UpdatedAt}
	if withBody {
		dest = append(dest, &body)
	}
	err := sc.Scan(dest...)
	a.Tags, a.BodyMD = tags, body
	if a.Tags == nil {
		a.Tags = []string{}
	}
	return a, err
}

func (s PGStore) ListArticles(ctx context.Context, f ArticleFilter) ([]Article, int, error) {
	q := &qb{}
	q.where = append(q.where, articleVisible)
	if f.Category != "" {
		q.add("c.slug = ?", f.Category)
	}
	if f.Tag != "" {
		q.add(`exists (select 1 from article_tag_links l join article_tags t on t.id = l.tag_id where l.article_id = a.id and t.slug = ?)`, f.Tag)
	}
	if f.Q != "" {
		pat := "%" + likeEscape(f.Q) + "%"
		q.args = append(q.args, pat)
		n := len(q.args)
		q.where = append(q.where, fmt.Sprintf(`(a.title ilike $%d escape '\' or coalesce(a.excerpt,'') ilike $%d escape '\' or a.body_md ilike $%d escape '\')`, n, n, n))
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "select count(*)"+articleFrom+"where "+q.clause(), q.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	lim, off := f.limitOffset()
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf("select %s%swhere %s order by coalesce(a.publish_at, a.created_at) desc, a.slug limit %d offset %d", articleCols, articleFrom, q.clause(), lim, off), q.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Article
	for rows.Next() {
		a, err := scanArticle(rows, false)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

func (s PGStore) GetArticle(ctx context.Context, slug string) (*Article, []Article, error) {
	a, err := scanArticle(s.DB.QueryRowContext(ctx, "select "+articleCols+", a.body_md"+articleFrom+"where a.slug = $1 and "+articleVisible, slug), true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	var related []Article
	if a.CategorySlug != "" {
		rows, err := s.DB.QueryContext(ctx, "select "+articleCols+articleFrom+"where c.slug = $1 and a.slug <> $2 and "+articleVisible+
			" order by coalesce(a.publish_at, a.created_at) desc limit 3", a.CategorySlug, slug)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanArticle(rows, false)
			if err != nil {
				return nil, nil, err
			}
			related = append(related, r)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
	}
	return &a, related, nil
}

func (s PGStore) ArticleFacets(ctx context.Context) (ArticleFacets, error) {
	var f ArticleFacets
	var err error
	if f.Categories, err = s.facets(ctx, `select distinct c.slug, c.name from article_categories c join articles a on a.category_id = c.id where `+articleVisible+` order by c.name`); err != nil {
		return f, err
	}
	f.Tags, err = s.facets(ctx, `select distinct t.slug, t.name from article_tags t
		join article_tag_links l on l.tag_id = t.id join articles a on a.id = l.article_id where `+articleVisible+` order by t.name`)
	return f, err
}

var _ Store = PGStore{}
var _ Store = EmptyStore{}
