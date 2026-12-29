-- 0006_consultations.sql: consultation booking (configurable availability, no double booking)
begin;

alter table consultation_requests
  add column inquiry_id uuid references project_inquiries(id) on delete set null,
  add column duration_minutes int not null default 30 check (duration_minutes between 15 and 120),
  add column meeting_url text check (meeting_url is null or meeting_url ~* '^https://'),
  add column staff_note text check (staff_note is null or char_length(staff_note) <= 500),
  add column confirmed_at timestamptz,
  add column consent_at timestamptz,
  add column updated_at timestamptz not null default now();

-- "preferred_start" is the booked start time. Only one active booking may start at a given moment.
create unique index consultation_one_active_per_start on consultation_requests (preferred_start) where status in ('requested','confirmed');
create index consultation_start on consultation_requests (preferred_start);
create trigger consultation_requests_updated before update on consultation_requests for each row execute function set_updated_at();

commit;
