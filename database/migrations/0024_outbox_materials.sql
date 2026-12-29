-- Emails that failed, waiting to be retried. Rows are deleted once sent or given up on.
create table email_outbox (
  id uuid primary key default gen_random_uuid(),
  message jsonb not null, attempts int not null default 0,
  next_at timestamptz not null default now() + interval '5 minutes',
  created_at timestamptz not null default now()
);
alter table email_outbox enable row level security;
-- One downloadable resource per lesson, held elsewhere and linked over https.
alter table course_lessons add column resource_url text not null default '';
