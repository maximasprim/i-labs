-- Phase 3c: working together inside the client portal. Shared documents (with optional client approval), a discussion thread per
-- project, and change requests. The same tenant rule as 0013 applies to every table: a client reaches only rows of a project in an
-- organization they actively belong to, and never anything staff have not shared. As before, no client database role has a table
-- grant; the website reaches this data only through the API, and the policies are defence in depth proven by rls_check.sql.

create type change_request_status as enum ('submitted', 'under_review', 'accepted', 'declined', 'withdrawn');

-- A file shared with a project. The file itself lives in private storage under a random key; clients never get a link to storage,
-- they download through the API, which checks membership on every request. A document is invisible to clients until staff share it.
create table project_documents (
  id uuid primary key default gen_random_uuid(),
  project_id uuid not null references client_projects(id) on delete cascade,
  title text not null check (char_length(title) between 1 and 160),
  description text not null default '' check (char_length(description) <= 1000),
  storage_key text not null unique check (storage_key ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.[a-z0-9]{2,5}$'),
  display_name text not null check (char_length(display_name) between 1 and 120),
  kind text not null check (char_length(kind) between 1 and 20),
  content_type text not null check (char_length(content_type) between 3 and 100),
  size_bytes integer not null check (size_bytes > 0),
  sha256 text not null check (sha256 ~ '^[a-f0-9]{64}$'),
  uploaded_by uuid references profiles(id) on delete set null,
  shared_at timestamptz, -- null = staff only
  requires_approval boolean not null default false,
  approved_by uuid references client_accounts(id) on delete set null,
  approved_at timestamptz,
  approval_comment text check (approval_comment is null or char_length(approval_comment) <= 1000),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  check (approved_at is null or (requires_approval and shared_at is not null))
);
create index project_documents_project on project_documents (project_id, created_at desc);

-- However a document's row disappears, its stored file is queued for removal (the same rule as attachments and pictures).
create function queue_document_file_for_deletion() returns trigger as $$
begin
  insert into public.storage_orphans (storage_key) values (old.storage_key) on conflict do nothing;
  return old;
end;
$$ language plpgsql security definer set search_path = public, pg_temp;
create trigger project_documents_deleted after delete on project_documents for each row execute function queue_document_file_for_deletion();

-- The project's discussion: one append-only thread per project, written by staff or by a client, never by both at once. Rows are
-- never edited or deleted through the API, so the conversation is a record.
create table project_messages (
  id uuid primary key default gen_random_uuid(),
  project_id uuid not null references client_projects(id) on delete cascade,
  author_staff_id uuid references profiles(id) on delete set null,
  author_client_id uuid references client_accounts(id) on delete set null,
  -- who wrote it, kept even if the account is later removed, so an old message never turns into someone else's
  author_name text not null check (char_length(author_name) between 1 and 120),
  from_staff boolean not null,
  body text not null check (char_length(body) between 1 and 3000),
  created_at timestamptz not null default now(),
  check (from_staff or author_staff_id is null)
);
create index project_messages_project on project_messages (project_id, created_at, id);

create table change_requests (
  id uuid primary key default gen_random_uuid(),
  project_id uuid not null references client_projects(id) on delete cascade,
  title text not null check (char_length(title) between 1 and 160),
  description text not null check (char_length(description) between 1 and 3000),
  status change_request_status not null default 'submitted',
  requested_by uuid references client_accounts(id) on delete set null,
  requested_by_name text not null check (char_length(requested_by_name) between 1 and 120),
  staff_response text check (staff_response is null or char_length(staff_response) <= 2000),
  decided_by uuid references profiles(id) on delete set null,
  decided_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  check ((status in ('accepted', 'declined')) = (decided_at is not null))
);
create index change_requests_project on change_requests (project_id, created_at desc);

do $$ declare t text; begin
  foreach t in array array['project_documents', 'project_messages', 'change_requests'] loop
    execute format('alter table %I enable row level security', t);
    execute format('create policy staff_all_%s on %I for all using (portal_staff()) with check (portal_staff())', t, t);
  end loop;
  foreach t in array array['project_documents', 'change_requests'] loop
    execute format('create trigger %I_updated before update on %I for each row execute function set_updated_at()', t, t);
  end loop;
end $$;

-- Clients: read-only, inside their own organization's projects. Documents only once shared; the discussion and change requests
-- are the whole organization's to see (every member of the organization sees the same thread).
create policy client_read_shared_documents on project_documents for select
  using (shared_at is not null and shared_at <= now() and can_view_project(project_id));
create policy client_read_messages on project_messages for select using (can_view_project(project_id));
create policy client_read_change_requests on change_requests for select using (can_view_project(project_id));
