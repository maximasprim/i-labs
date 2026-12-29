package catalog

import (
	"context"
	"regexp"
	"strings"
)

// ArticleRef is a short, public pointer to a published article. It is what the website assistant is allowed to know about.
type ArticleRef struct {
	Slug    string
	Title   string
	Snippet string
}

var (
	wordRe = regexp.MustCompile(`[\pL\pN]{3,}`)
	// Words that appear in almost every request and say nothing about the topic.
	generic = map[string]bool{"need": true, "want": true, "looking": true, "help": true, "please": true, "would": true, "like": true,
		"have": true, "with": true, "that": true, "this": true, "from": true, "your": true, "about": true, "our": true, "can": true,
		"could": true, "know": true, "something": true, "build": true, "make": true, "get": true, "how": true, "what": true, "for": true}
)

// searchTerms turns free text into a bounded list of plain words. No operators or quotes survive, so visitor text
// cannot change the shape of the search.
func searchTerms(q string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range wordRe.FindAllString(strings.ToLower(q), -1) {
		if generic[w] || seen[w] || len(w) > 30 {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) == 10 {
			break
		}
	}
	return out
}

// minRelevance drops weak matches so the assistant only points to reading that is really about the question.
const minRelevance = 0.02

var markers = strings.NewReplacer("⟦", "", "⟧", "")

const ftsDoc = `to_tsvector('english', coalesce(a.title, '') || ' ' || coalesce(a.excerpt, '') || ' ' || a.body_md)`

// SearchArticleRefs finds published articles that match the words in q, best first. It applies the same visibility
// rule as the public Insights pages, so drafts, archived and not-yet-due scheduled articles can never be returned.
func (s PGStore) SearchArticleRefs(ctx context.Context, q string, limit int) ([]ArticleRef, error) {
	terms := searchTerms(q)
	if len(terms) == 0 || limit < 1 {
		return []ArticleRef{}, nil
	}
	if limit > 5 {
		limit = 5
	}
	query := strings.Join(terms, " or ")
	rows, err := s.DB.QueryContext(ctx, `
		select a.slug, a.title,
		       ts_headline('english', coalesce(a.excerpt, '') || ' ' || a.body_md, k.q, 'MaxWords=40, MinWords=15, StartSel=⟦, StopSel=⟧')
		from articles a, websearch_to_tsquery('english', $1) as k(q)
		where `+articleVisible+` and `+ftsDoc+` @@ k.q and ts_rank(`+ftsDoc+`, k.q) >= $3
		order by ts_rank(`+ftsDoc+`, k.q) desc, coalesce(a.publish_at, a.created_at) desc, a.slug
		limit $2`, query, limit, minRelevance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArticleRef{}
	for rows.Next() {
		var r ArticleRef
		if err := rows.Scan(&r.Slug, &r.Title, &r.Snippet); err != nil {
			return nil, err
		}
		r.Snippet = markers.Replace(r.Snippet) // Postgres cannot highlight with empty markers, so strip the ones it used
		out = append(out, r)
	}
	return out, rows.Err()
}
