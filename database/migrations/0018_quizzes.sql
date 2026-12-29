-- A lesson may have multiple-choice questions; all must be answered correctly to complete it.
create table lesson_questions (
  id uuid primary key default gen_random_uuid(),
  lesson_id uuid not null references course_lessons(id) on delete cascade,
  prompt text not null, options text[] not null check (cardinality(options) between 2 and 6),
  correct int not null check (correct >= 0 and correct < cardinality(options)),
  created_at timestamptz not null default now()
);
create index lesson_questions_lesson_idx on lesson_questions (lesson_id, created_at);
alter table lesson_questions enable row level security;
