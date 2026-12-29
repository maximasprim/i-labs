// Package catalog serves published public content: portfolio, Innovation Lab and articles.
// Only published rows are ever returned; drafts, archived and not-yet-due scheduled items stay hidden.
package catalog

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type Image struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
}

type Facet struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Project struct {
	Slug         string    `json:"slug"`
	Name         string    `json:"name"`
	Designation  string    `json:"designation"` // client | internal_product | demonstration
	IndustrySlug string    `json:"industrySlug"`
	SolutionType string    `json:"solutionType"`
	Challenge    string    `json:"challenge"`
	Solution     string    `json:"solution"`
	Results      string    `json:"results"`
	ExternalURL  string    `json:"externalUrl"`
	Images       []Image   `json:"images"`
	Technologies []string  `json:"technologies"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Link struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type Product struct {
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	LogoURL         string    `json:"logoUrl"`
	Category        string    `json:"category"`
	IndustrySlug    string    `json:"industrySlug"`
	Problem         string    `json:"problem"`
	Features        []string  `json:"features"`
	TechStack       []string  `json:"techStack"`
	Images          []Image   `json:"images"`
	Stage           string    `json:"stage"`     // concept | prototype | beta | live
	Ownership       string    `json:"ownership"` // owned | client | experimental | third_party
	WebsiteURL      string    `json:"websiteUrl"`
	DemoURL         string    `json:"demoUrl"`
	UpdatedAt       time.Time `json:"updatedAt"`
	RelatedProjects []Link    `json:"relatedProjects,omitempty"`
	RelatedArticles []Link    `json:"relatedArticles,omitempty"`
}

type Article struct {
	Slug            string    `json:"slug"`
	Title           string    `json:"title"`
	Excerpt         string    `json:"excerpt"`
	BodyMD          string    `json:"bodyMd,omitempty"` // detail only
	AuthorName      string    `json:"authorName"`
	AuthorBio       string    `json:"authorBio,omitempty"`
	CategorySlug    string    `json:"categorySlug"`
	CategoryName    string    `json:"categoryName"`
	Tags            []string  `json:"tags"`
	ReadingMinutes  int       `json:"readingMinutes"`
	CanonicalURL    string    `json:"canonicalUrl,omitempty"`
	MetaDescription string    `json:"metaDescription,omitempty"`
	PublishedAt     time.Time `json:"publishedAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Page struct{ Page, PageSize int }

type ProjectFilter struct {
	Page
	Industry, Type, Tech string
}
type ProductFilter struct {
	Page
	Category, Stage, Ownership string
}
type ArticleFilter struct {
	Page
	Q, Category, Tag string
}

type ProjectFacets struct {
	Industries   []string `json:"industries"`
	Types        []string `json:"types"`
	Technologies []Facet  `json:"technologies"`
}
type ProductFacets struct {
	Categories []string `json:"categories"`
	Stages     []string `json:"stages"`
	Ownerships []string `json:"ownerships"`
}
type ArticleFacets struct {
	Categories []Facet `json:"categories"`
	Tags       []Facet `json:"tags"`
}

type Store interface {
	ListProjects(ctx context.Context, f ProjectFilter) ([]Project, int, error)
	GetProject(ctx context.Context, slug string) (*Project, error)
	ProjectFacets(ctx context.Context) (ProjectFacets, error)

	ListProducts(ctx context.Context, f ProductFilter) ([]Product, int, error)
	GetProduct(ctx context.Context, slug string) (*Product, error)
	ProductFacets(ctx context.Context) (ProductFacets, error)

	ListArticles(ctx context.Context, f ArticleFilter) ([]Article, int, error)
	GetArticle(ctx context.Context, slug string) (*Article, []Article, error)
	ArticleFacets(ctx context.Context) (ArticleFacets, error)
}

// EmptyStore is the development fallback when no database is configured: nothing is published.
type EmptyStore struct{}

func (EmptyStore) ListProjects(context.Context, ProjectFilter) ([]Project, int, error) {
	return nil, 0, nil
}
func (EmptyStore) GetProject(context.Context, string) (*Project, error) { return nil, ErrNotFound }
func (EmptyStore) ProjectFacets(context.Context) (ProjectFacets, error) { return ProjectFacets{}, nil }
func (EmptyStore) ListProducts(context.Context, ProductFilter) ([]Product, int, error) {
	return nil, 0, nil
}
func (EmptyStore) GetProduct(context.Context, string) (*Product, error) { return nil, ErrNotFound }
func (EmptyStore) ProductFacets(context.Context) (ProductFacets, error) { return ProductFacets{}, nil }
func (EmptyStore) ListArticles(context.Context, ArticleFilter) ([]Article, int, error) {
	return nil, 0, nil
}
func (EmptyStore) GetArticle(context.Context, string) (*Article, []Article, error) {
	return nil, nil, ErrNotFound
}
func (EmptyStore) ArticleFacets(context.Context) (ArticleFacets, error) { return ArticleFacets{}, nil }
