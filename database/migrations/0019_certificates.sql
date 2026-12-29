-- Attendance per student, and certificates approved by one named person.
alter table course_enrolments add column attended int not null default 0, add column held int not null default 0,
  add constraint attendance_range check (held between 0 and 500 and attended between 0 and held);
create table certificates (
  id uuid primary key default gen_random_uuid(),
  number text not null unique,
  enrolment_id uuid references course_enrolments(id) on delete set null,
  full_name text not null, course_title text not null, approver_name text not null,
  approved_by uuid not null, issued_at timestamptz not null default now(), revoked_at timestamptz
);
create unique index certificates_one_live on certificates (enrolment_id) where revoked_at is null;
alter table certificates enable row level security;
