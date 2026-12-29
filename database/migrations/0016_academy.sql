-- Technology Academy: catalogue, scheduled dates and registration requests. All access goes through the API.
create table courses (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique check (slug ~ '^[a-z0-9-]{1,100}$'),
  title text not null, summary text not null, description text not null default '',
  objectives text[] not null default '{}',
  format text not null check (format in ('corporate','online','in_person','workshop')),
  price_label text not null default '', instructor_name text not null default '', instructor_bio text not null default '',
  status text not null default 'draft' check (status in ('draft','published','archived')),
  created_at timestamptz not null default now(), updated_at timestamptz not null default now()
);
create table course_sessions (
  id uuid primary key default gen_random_uuid(),
  course_id uuid not null references courses(id) on delete cascade,
  starts_at timestamptz not null, location text not null default ''
);
create index course_sessions_course_idx on course_sessions (course_id, starts_at);
-- course_id is null for a corporate training request that names no course.
create table course_registrations (
  id uuid primary key default gen_random_uuid(),
  reference text not null unique,
  course_id uuid references courses(id) on delete set null,
  session_id uuid references course_sessions(id) on delete set null,
  full_name text not null, email text not null, organisation text not null default '',
  seats int not null check (seats between 1 and 500), message text not null default '',
  status text not null default 'new' check (status in ('new','confirmed','waitlisted','cancelled')),
  consent_at timestamptz not null, created_at timestamptz not null default now()
);
alter table courses enable row level security;
alter table course_sessions enable row level security;
alter table course_registrations enable row level security;
