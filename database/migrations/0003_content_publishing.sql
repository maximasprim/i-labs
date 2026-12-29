-- 0003_content_publishing.sql: Innovation Lab products, portfolio fields, scheduled article publishing
begin;

create type product_stage as enum ('concept', 'prototype', 'beta', 'live');
create type product_ownership as enum ('owned', 'client', 'experimental', 'third_party');

-- Visibility rule for articles, shared by RLS and the API: published, or scheduled and due.
create or replace function article_is_public(s publish_status, at timestamptz) returns boolean
language sql stable as $$
  select (s = 'published' and (at is null or at <= now())) or (s = 'scheduled' and at is not null and at <= now())
$$;

drop policy public_read_articles on articles;
create policy public_read_articles on articles for select using (article_is_public(status, publish_at));
drop policy public_read_tag_links on article_tag_links;
create policy public_read_tag_links on article_tag_links for select
  using (exists (select 1 from articles a where a.id = article_id and article_is_public(a.status, a.publish_at)));

-- Portfolio additions
alter table projects add column industry_slug text;
alter table projects add column images jsonb not null default '[]';
alter table projects add constraint projects_url_chk check (external_url is null or external_url ~* '^https?://');
create index projects_public on projects (status, industry_slug);

-- Innovation Lab
create table products (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null,
  logo_url text,
  category text not null,
  industry_slug text,
  problem text,
  features jsonb not null default '[]',
  tech_stack jsonb not null default '[]',
  images jsonb not null default '[]',
  stage product_stage not null default 'concept',
  ownership product_ownership not null default 'owned',
  website_url text check (website_url is null or website_url ~* '^https?://'),
  demo_url text check (demo_url is null or demo_url ~* '^https?://'),
  status publish_status not null default 'draft',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create index products_public on products (status, category);
create trigger products_updated before update on products for each row execute function set_updated_at();

create table product_projects (
  product_id uuid references products(id) on delete cascade,
  project_id uuid references projects(id) on delete cascade,
  primary key (product_id, project_id)
);
create table product_articles (
  product_id uuid references products(id) on delete cascade,
  article_id uuid references articles(id) on delete cascade,
  primary key (product_id, article_id)
);

alter table products enable row level security;
alter table product_projects enable row level security;
alter table product_articles enable row level security;

create policy public_read_products on products for select using (status = 'published');
create policy staff_all_products on products for all
  using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy public_read_product_projects on product_projects for select using (
  exists (select 1 from products p where p.id = product_id and p.status = 'published')
  and exists (select 1 from projects j where j.id = project_id and j.status = 'published'));
create policy public_read_product_articles on product_articles for select using (
  exists (select 1 from products p where p.id = product_id and p.status = 'published')
  and exists (select 1 from articles a where a.id = article_id and article_is_public(a.status, a.publish_at)));
create policy staff_product_projects on product_projects for all
  using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy staff_product_articles on product_articles for all
  using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));

commit;
