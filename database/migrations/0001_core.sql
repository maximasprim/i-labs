-- 0001_core.sql: Phase 1 schema (public content, inquiries, admin, audit)
begin;

create extension if not exists pgcrypto;

create type publish_status as enum ('draft', 'scheduled', 'published', 'archived');
create type admin_role as enum ('owner', 'admin', 'editor', 'sales');
create type lead_status as enum ('new', 'contacted', 'qualified', 'proposal', 'won', 'lost', 'spam');

create or replace function set_updated_at() returns trigger as $$
begin new.updated_at = now(); return new; end; $$ language plpgsql;

-- Admin profiles (linked to Supabase Auth)
create table profiles (
  id uuid primary key references auth.users(id) on delete cascade,
  full_name text not null,
  role admin_role not null default 'editor',
  is_active boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

create or replace function is_staff(allowed admin_role[] default array['owner','admin','editor','sales']::admin_role[])
returns boolean language sql stable security definer set search_path = public as $$
  select exists (select 1 from profiles p where p.id = auth.uid() and p.is_active and p.role = any(allowed));
$$;

-- Services
create table service_categories (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null,
  sort_order int not null default 0
);

create table services (
  id uuid primary key default gen_random_uuid(),
  category_id uuid references service_categories(id) on delete set null,
  slug text not null unique,
  title text not null,
  summary text not null,
  problem text,
  solution text,
  deliverables jsonb not null default '[]',
  technologies jsonb not null default '[]',
  icon text,
  is_featured boolean not null default false,
  sort_order int not null default 0,
  status publish_status not null default 'draft',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create index services_status_sort on services (status, sort_order);

create table faqs (
  id uuid primary key default gen_random_uuid(),
  service_id uuid references services(id) on delete cascade,
  question text not null,
  answer text not null,
  sort_order int not null default 0,
  status publish_status not null default 'draft'
);
create index faqs_service on faqs (service_id);

create table industries (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null,
  summary text not null,
  needs jsonb not null default '[]',
  sort_order int not null default 0,
  status publish_status not null default 'draft',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

-- Technology catalogue
create table technologies (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null,
  category text not null,
  sort_order int not null default 0,
  status publish_status not null default 'published'
);

-- Portfolio / case studies
create table projects (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null,
  designation text not null check (designation in ('client','internal_product','demonstration')),
  industry_id uuid references industries(id) on delete set null,
  solution_type text,
  challenge text,
  solution text,
  results text,
  external_url text,
  cover_media_id uuid,
  status publish_status not null default 'draft',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create table project_technologies (
  project_id uuid references projects(id) on delete cascade,
  technology_id uuid references technologies(id) on delete cascade,
  primary key (project_id, technology_id)
);

-- Authors and articles
create table authors (
  id uuid primary key default gen_random_uuid(),
  profile_id uuid references profiles(id) on delete set null,
  slug text not null unique,
  name text not null,
  bio text,
  avatar_url text
);
create table article_categories (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null
);
create table articles (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  title text not null,
  excerpt text,
  body_md text not null,
  author_id uuid references authors(id) on delete set null,
  category_id uuid references article_categories(id) on delete set null,
  reading_minutes int,
  canonical_url text,
  meta_description text,
  status publish_status not null default 'draft',
  publish_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create index articles_public on articles (status, publish_at desc);
create table article_tags (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null
);
create table article_tag_links (
  article_id uuid references articles(id) on delete cascade,
  tag_id uuid references article_tags(id) on delete cascade,
  primary key (article_id, tag_id)
);

-- Media metadata
create table media (
  id uuid primary key default gen_random_uuid(),
  storage_path text not null unique,
  alt_text text,
  mime_type text not null,
  size_bytes bigint not null,
  uploaded_by uuid references profiles(id) on delete set null,
  created_at timestamptz not null default now()
);

-- Leads
create table project_inquiries (
  id uuid primary key default gen_random_uuid(),
  reference text not null unique,
  full_name text not null,
  email text not null,
  organization text,
  country text,
  service_slug text,
  description text not null,
  budget_range text,
  timeline text,
  contact_method text,
  source text not null default 'website',
  status lead_status not null default 'new',
  assigned_to uuid references profiles(id) on delete set null,
  follow_up_at timestamptz,
  first_response_at timestamptz,
  consent_at timestamptz not null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create index inquiries_status_created on project_inquiries (status, created_at desc);
create index inquiries_assigned on project_inquiries (assigned_to);

create table lead_notes (
  id uuid primary key default gen_random_uuid(),
  inquiry_id uuid not null references project_inquiries(id) on delete cascade,
  author_id uuid references profiles(id) on delete set null,
  body text not null,
  created_at timestamptz not null default now()
);
create index lead_notes_inquiry on lead_notes (inquiry_id);

create table consent_records (
  id uuid primary key default gen_random_uuid(),
  inquiry_id uuid references project_inquiries(id) on delete cascade,
  purpose text not null,
  policy_version text not null,
  granted_at timestamptz not null default now()
);

create table consultation_requests (
  id uuid primary key default gen_random_uuid(),
  reference text not null unique,
  full_name text not null,
  email text not null,
  timezone text not null,
  preferred_start timestamptz not null,
  topic text,
  status text not null default 'requested' check (status in ('requested','confirmed','completed','cancelled')),
  created_at timestamptz not null default now()
);

-- Settings and audit
create table site_settings (
  key text primary key,
  value jsonb not null,
  updated_at timestamptz not null default now()
);
create table audit_logs (
  id bigint generated always as identity primary key,
  actor_id uuid references profiles(id) on delete set null,
  action text not null,
  entity text not null,
  entity_id text,
  detail jsonb,
  created_at timestamptz not null default now()
);
create index audit_created on audit_logs (created_at desc);

-- updated_at triggers
do $$ declare t text; begin
  foreach t in array array['profiles','services','industries','projects','articles','project_inquiries'] loop
    execute format('create trigger %I_updated before update on %I for each row execute function set_updated_at()', t, t);
  end loop; end $$;

-- Row Level Security: enabled everywhere
do $$ declare t text; begin
  foreach t in array array['profiles','service_categories','services','faqs','industries','technologies','projects','project_technologies','authors','article_categories','articles','article_tags','article_tag_links','media','project_inquiries','lead_notes','consent_records','consultation_requests','site_settings','audit_logs'] loop
    execute format('alter table %I enable row level security', t);
  end loop; end $$;

-- Public read of published content only
create policy public_read_services on services for select using (status = 'published');
create policy public_read_faqs on faqs for select using (status = 'published');
create policy public_read_industries on industries for select using (status = 'published');
create policy public_read_technologies on technologies for select using (status = 'published');
create policy public_read_projects on projects for select using (status = 'published');
create policy public_read_project_tech on project_technologies for select
  using (exists (select 1 from projects p where p.id = project_id and p.status = 'published'));
create policy public_read_categories on service_categories for select using (true);
create policy public_read_authors on authors for select using (true);
create policy public_read_article_categories on article_categories for select using (true);
create policy public_read_tags on article_tags for select using (true);
create policy public_read_articles on articles for select
  using (status = 'published' and (publish_at is null or publish_at <= now()));
create policy public_read_tag_links on article_tag_links for select
  using (exists (select 1 from articles a where a.id = article_id and a.status = 'published'));

-- Staff access (content)
create policy staff_all_services on services for all using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy staff_all_faqs on faqs for all using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy staff_all_industries on industries for all using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy staff_all_projects on projects for all using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy staff_all_articles on articles for all using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));
create policy staff_all_media on media for all using (is_staff(array['owner','admin','editor']::admin_role[])) with check (is_staff(array['owner','admin','editor']::admin_role[]));

-- Staff access (leads). There is deliberately NO public policy on lead tables.
create policy staff_leads on project_inquiries for all using (is_staff(array['owner','admin','sales']::admin_role[])) with check (is_staff(array['owner','admin','sales']::admin_role[]));
create policy staff_notes on lead_notes for all using (is_staff(array['owner','admin','sales']::admin_role[])) with check (is_staff(array['owner','admin','sales']::admin_role[]));
create policy staff_consent on consent_records for select using (is_staff(array['owner','admin']::admin_role[]));
create policy staff_consults on consultation_requests for all using (is_staff(array['owner','admin','sales']::admin_role[])) with check (is_staff(array['owner','admin','sales']::admin_role[]));

-- Admin only
create policy admin_profiles on profiles for all using (is_staff(array['owner','admin']::admin_role[])) with check (is_staff(array['owner','admin']::admin_role[]));
create policy self_profile on profiles for select using (id = auth.uid());
create policy admin_settings on site_settings for all using (is_staff(array['owner','admin']::admin_role[])) with check (is_staff(array['owner','admin']::admin_role[]));
create policy admin_audit_read on audit_logs for select using (is_staff(array['owner','admin']::admin_role[]));

commit;
