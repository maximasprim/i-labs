-- Lessons, enrolments and progress. All access goes through the API.
create table course_lessons (
  id uuid primary key default gen_random_uuid(),
  course_id uuid not null references courses(id) on delete cascade,
  title text not null, body text not null, created_at timestamptz not null default now()
);
create index course_lessons_course_idx on course_lessons (course_id, created_at);
create table course_enrolments (
  id uuid primary key default gen_random_uuid(),
  course_id uuid not null references courses(id) on delete cascade,
  user_id uuid not null references auth.users(id) on delete cascade,
  created_at timestamptz not null default now(), unique (course_id, user_id)
);
create table lesson_completions (
  enrolment_id uuid not null references course_enrolments(id) on delete cascade,
  lesson_id uuid not null references course_lessons(id) on delete cascade,
  completed_at timestamptz not null default now(), primary key (enrolment_id, lesson_id)
);
alter table course_lessons enable row level security;
alter table course_enrolments enable row level security;
alter table lesson_completions enable row level security;
