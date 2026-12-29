-- Phase 3a: the client project portal foundation. Clients belong to organizations; they see only their own organization's
-- projects, milestones and published updates, and approvers can approve milestones that ask for it.
--
-- Access model (the point of this migration):
--   * A client is an ordinary signed-in account (auth.users) with a client_accounts row. They are NOT staff (no profiles row).
--   * What a client may see is decided only by active organization membership (is_org_member / can_view_project below).
--   * Staff who manage client work: owner, admin, project_manager.
--   * Clients never write directly. Approvals go through the Go API, which checks membership and role and audits who approved.
--   * Like the leads tables, no client database role has any table grant: the website reaches this data only through the API.
--     The policies below are defence in depth, and database/tests/rls_check.sql proves them with a temporary grant.

create type organization_status as enum ('active', 'archived');
create type client_role as enum ('member', 'approver');
create type client_project_status as enum ('planning', 'active', 'on_hold', 'completed', 'cancelled');
create type milestone_status as enum ('upcoming', 'in_progress', 'awaiting_approval', 'approved', 'done');

create table client_accounts (
  id uuid primary key references auth.users(id) on delete cascade,
  full_name text not null check (char_length(full_name) between 1 and 120),
  is_active boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

create table organizations (
  id uuid primary key default gen_random_uuid(),
  name text not null check (char_length(name) between 1 and 120),
  slug text not null unique check (char_length(slug) <= 60 and slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  status organization_status not null default 'active',
  created_by uuid references profiles(id) on delete set null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

create table organization_members (
  id uuid primary key default gen_random_uuid(),
  org_id uuid not null references organizations(id) on delete cascade,
  user_id uuid not null references client_accounts(id) on delete cascade,
  role client_role not null default 'member',
  is_active boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (org_id, user_id)
);
create index organization_members_user on organization_members (user_id) where is_active;

-- An invitation is a one-time secret sent to one email address. Only the SHA-256 of the secret is stored. Accepting needs the
-- secret AND a signed-in account whose confirmed email is the invited address, so a leaked link alone grants nothing.
create table client_invitations (
  id uuid primary key default gen_random_uuid(),
  org_id uuid not null references organizations(id) on delete cascade,
  email text not null check (email = lower(email) and char_length(email) between 3 and 200),
  role client_role not null default 'member',
  token_hash text not null unique check (char_length(token_hash) = 64),
  expires_at timestamptz not null,
  accepted_at timestamptz,
  accepted_by uuid references client_accounts(id) on delete set null,
  revoked_at timestamptz,
  created_by uuid references profiles(id) on delete set null,
  created_at timestamptz not null default now(),
  check (accepted_at is null or revoked_at is null)
);
create unique index client_invitations_open on client_invitations (org_id, email) where accepted_at is null and revoked_at is null;

create table client_projects (
  id uuid primary key default gen_random_uuid(),
  -- restrict: an organization with projects is archived, never deleted, so project history cannot vanish by accident
  org_id uuid not null references organizations(id) on delete restrict,
  name text not null check (char_length(name) between 1 and 160),
  summary text not null default '' check (char_length(summary) <= 2000),
  status client_project_status not null default 'planning',
  starts_on date,
  target_date date,
  manager_id uuid references profiles(id) on delete set null,
  created_by uuid references profiles(id) on delete set null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  check (target_date is null or starts_on is null or target_date >= starts_on)
);
create index client_projects_org on client_projects (org_id, created_at desc);

create table project_milestones (
  id uuid primary key default gen_random_uuid(),
  project_id uuid not null references client_projects(id) on delete cascade,
  title text not null check (char_length(title) between 1 and 160),
  description text not null default '' check (char_length(description) <= 2000),
  due_on date,
  status milestone_status not null default 'upcoming',
  sort_order int not null default 0,
  requires_approval boolean not null default false,
  approved_by uuid references client_accounts(id) on delete set null,
  approved_at timestamptz,
  approval_comment text check (approval_comment is null or char_length(approval_comment) <= 1000),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  -- a milestone is "approved" exactly when it has an approval time; nothing can be marked approved without one
  check ((status = 'approved') = (approved_at is not null)),
  check (status <> 'approved' or requires_approval)
);
create index project_milestones_project on project_milestones (project_id, sort_order, created_at);

create table project_updates (
  id uuid primary key default gen_random_uuid(),
  project_id uuid not null references client_projects(id) on delete cascade,
  title text not null check (char_length(title) between 1 and 160),
  body text not null check (char_length(body) between 1 and 5000),
  published_at timestamptz, -- null = draft: clients never see it
  author_id uuid references profiles(id) on delete set null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
create index project_updates_project on project_updates (project_id, published_at desc);

-- Who a client action is attributed to, in the audit trail (staff actions keep using actor_id).
alter table audit_logs add column client_actor_id uuid references client_accounts(id) on delete set null;

do $$ declare t text; begin
  foreach t in array array['client_accounts','organizations','organization_members','client_projects','project_milestones','project_updates'] loop
    execute format('create trigger %I_updated before update on %I for each row execute function set_updated_at()', t, t);
    execute format('alter table %I enable row level security', t);
  end loop;
  alter table client_invitations enable row level security;
end $$;

-- Helpers. security definer so a policy can look at membership without the caller needing access to the membership table.
create or replace function is_org_member(org uuid)
returns boolean language sql stable security definer set search_path = public as $$
  select exists (
    select 1 from organization_members m
      join client_accounts a on a.id = m.user_id
      join organizations o on o.id = m.org_id
    where m.org_id = org and m.user_id = auth.uid() and m.is_active and a.is_active and o.status = 'active');
$$;

create or replace function can_view_project(pid uuid)
returns boolean language sql stable security definer set search_path = public as $$
  select exists (select 1 from client_projects p where p.id = pid and is_org_member(p.org_id));
$$;

create or replace function portal_staff() returns boolean language sql stable security definer set search_path = public as $$
  select is_staff(array['owner','admin','project_manager']::admin_role[]);
$$;

-- Staff who run client work: everything.
create policy staff_all_organizations on organizations for all using (portal_staff()) with check (portal_staff());
create policy staff_all_org_members on organization_members for all using (portal_staff()) with check (portal_staff());
create policy staff_all_invitations on client_invitations for all using (portal_staff()) with check (portal_staff());
create policy staff_all_client_accounts on client_accounts for all using (portal_staff()) with check (portal_staff());
create policy staff_all_client_projects on client_projects for all using (portal_staff()) with check (portal_staff());
create policy staff_all_milestones on project_milestones for all using (portal_staff()) with check (portal_staff());
create policy staff_all_updates on project_updates for all using (portal_staff()) with check (portal_staff());

-- Clients: read-only, and only inside organizations they actively belong to. Invitations are never readable by clients
-- (they hold email addresses and secret hashes). Drafts are never readable by clients.
create policy client_read_own_account on client_accounts for select using (id = auth.uid() and is_active);
create policy client_read_own_org on organizations for select using (is_org_member(id));
-- Clients see who currently shares their organization, not people whose access was removed.
create policy client_read_org_members on organization_members for select using (is_active and is_org_member(org_id));
create policy client_read_projects on client_projects for select using (is_org_member(org_id));
create policy client_read_milestones on project_milestones for select using (can_view_project(project_id));
create policy client_read_published_updates on project_updates for select
  using (published_at is not null and published_at <= now() and can_view_project(project_id));
