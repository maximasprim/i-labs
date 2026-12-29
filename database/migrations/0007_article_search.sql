-- Full-text search over articles, used by the website assistant to find approved reading to point visitors to.
-- The expression must match services/api/internal/catalog/related.go exactly, or Postgres will not use the index.
create index if not exists articles_fts on articles
  using gin (to_tsvector('english', coalesce(title, '') || ' ' || coalesce(excerpt, '') || ' ' || body_md));
