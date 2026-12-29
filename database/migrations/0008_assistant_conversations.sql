-- 0008_assistant_conversations.sql: optional saved assistant conversations, for staff review.
-- Nothing is written here unless the operator sets ASSISTANT_RETENTION_DAYS above zero. Rows carry their own
-- expiry and are deleted automatically by the API. Visitor text is stored with emails, links and phone numbers removed.
begin;

create table assistant_conversations (
  id uuid primary key default gen_random_uuid(),
  session_id text not null unique check (session_id ~ '^[A-Za-z0-9_-]{20,64}$'),
  started_at timestamptz not null default now(),
  last_message_at timestamptz not null default now(),
  expires_at timestamptz not null,
  message_count int not null default 0 check (message_count >= 0),
  escalated boolean not null default false
);
create index assistant_conversations_expires on assistant_conversations (expires_at);
create index assistant_conversations_recent on assistant_conversations (last_message_at desc);

create table assistant_messages (
  id bigint generated always as identity primary key,
  conversation_id uuid not null references assistant_conversations(id) on delete cascade,
  role text not null check (role in ('visitor','assistant')),
  content text not null check (char_length(content) <= 3000),
  mode text check (mode in ('ai','fallback','escalated','limited','unavailable')),
  created_at timestamptz not null default now()
);
create index assistant_messages_conversation on assistant_messages (conversation_id, id);

alter table assistant_conversations enable row level security;
alter table assistant_messages enable row level security;

-- There is deliberately NO public policy. Staff who handle leads may read; only owners and admins may change or erase.
create policy staff_read_conversations on assistant_conversations for select
  using (is_staff(array['owner','admin','sales']::admin_role[]));
create policy admin_all_conversations on assistant_conversations for all
  using (is_staff(array['owner','admin']::admin_role[])) with check (is_staff(array['owner','admin']::admin_role[]));
create policy staff_read_messages on assistant_messages for select
  using (is_staff(array['owner','admin','sales']::admin_role[]));
create policy admin_all_messages on assistant_messages for all
  using (is_staff(array['owner','admin']::admin_role[])) with check (is_staff(array['owner','admin']::admin_role[]));

commit;
