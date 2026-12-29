-- 0002_project_briefs.sql: Smart Project Builder briefs, linked to the lead record
begin;

create table project_briefs (
  id uuid primary key default gen_random_uuid(),
  reference text not null unique,
  inquiry_id uuid not null references project_inquiries(id) on delete cascade,
  category text not null,
  answers jsonb not null,
  requirements_md text not null,
  request_consultation boolean not null default false,
  created_at timestamptz not null default now()
);
create index project_briefs_inquiry on project_briefs (inquiry_id);
create index project_briefs_created on project_briefs (created_at desc);

alter table project_briefs enable row level security;

-- Briefs contain lead data: staff only, no public policy.
create policy staff_briefs on project_briefs for all
  using (is_staff(array['owner','admin','sales']::admin_role[]))
  with check (is_staff(array['owner','admin','sales']::admin_role[]));

commit;
