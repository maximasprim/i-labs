-- 0005_lead_intelligence.sql: priority scoring, manual overrides and status history for reporting
begin;

alter table project_inquiries
  add column priority_score int check (priority_score between 0 and 100),
  add column priority_band text check (priority_band in ('high','medium','low')),
  add column score_factors jsonb,
  add column scored_at timestamptz,
  add column complexity text check (complexity in ('small','medium','large')),
  add column priority_override text check (priority_override in ('high','medium','low')),
  add column override_reason text,
  add column overridden_by uuid references profiles(id) on delete set null,
  add column overridden_at timestamptz,
  add constraint override_needs_reason check (
    (priority_override is null and override_reason is null)
    -- "is not null" is required: a CHECK passes when its expression is NULL, so length alone would accept a missing reason
    or (priority_override is not null and override_reason is not null and char_length(override_reason) between 3 and 500));

create index inquiries_priority_band on project_inquiries (priority_band);
create index inquiries_override on project_inquiries (priority_override) where priority_override is not null;

-- Every status change, so funnel reports can count leads that ever reached a stage.
create table lead_status_history (
  id bigint generated always as identity primary key,
  inquiry_id uuid not null references project_inquiries(id) on delete cascade,
  from_status lead_status,
  to_status lead_status not null,
  changed_by uuid references profiles(id) on delete set null,
  changed_at timestamptz not null default now(),
  approximate boolean not null default false
);
create index status_history_inquiry on lead_status_history (inquiry_id, changed_at);
create index status_history_to on lead_status_history (to_status);
alter table lead_status_history enable row level security;
create policy staff_status_history on lead_status_history for select
  using (is_staff(array['owner','admin','sales']::admin_role[]));

-- Existing leads: they all started as "new"; if they have moved on, we only know roughly when.
insert into lead_status_history (inquiry_id, from_status, to_status, changed_at)
  select id, null, 'new', created_at from project_inquiries;
insert into lead_status_history (inquiry_id, from_status, to_status, changed_at, approximate)
  select id, 'new', status, updated_at, true from project_inquiries where status <> 'new';

commit;
