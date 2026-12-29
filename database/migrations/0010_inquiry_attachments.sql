-- 0010_inquiry_attachments.sql: optional files a visitor attaches to a project inquiry.
--
-- How it works: the visitor's browser uploads each file first (POST /api/v1/uploads). The file is checked by its content,
-- stored privately, and recorded here as PENDING (inquiry_id is null, with an expiry). When the inquiry form is sent, the
-- API links the pending files to the new inquiry in the same transaction. Pending files nobody claims are deleted when
-- they expire. The file itself lives in private storage (local disk or a private Supabase Storage bucket), never in this
-- table, and is only ever reachable through the API by signed-in staff.
--
-- Nothing here is readable by the public: row level security is on and there is no public policy.
begin;

create table inquiry_attachments (
  id uuid primary key default gen_random_uuid(),
  -- The name of the file in storage. Always a random identifier plus an extension the API chose, never visitor text.
  storage_key text not null unique
    check (storage_key ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.[a-z0-9]{2,5}$'),
  -- A cleaned version of the visitor's file name, for display and for the download name.
  display_name text not null check (char_length(display_name) between 1 and 120),
  kind text not null check (kind in ('pdf', 'png', 'jpeg', 'txt', 'docx', 'xlsx')),
  content_type text not null,
  size_bytes int not null check (size_bytes > 0 and size_bytes <= 26214400),
  sha256 text not null check (sha256 ~ '^[a-f0-9]{64}$'),
  inquiry_id uuid references project_inquiries(id) on delete cascade,
  claimed_at timestamptz,
  expires_at timestamptz not null,
  created_at timestamptz not null default now(),
  -- A file is either still waiting to be claimed, or it belongs to an inquiry. Never half of each.
  check ((inquiry_id is null) = (claimed_at is null))
);
create index inquiry_attachments_inquiry on inquiry_attachments (inquiry_id) where inquiry_id is not null;
create index inquiry_attachments_pending_expiry on inquiry_attachments (expires_at) where inquiry_id is null;

-- Every way a row can disappear (staff erase, expiry, an inquiry being deleted) leaves its storage key here, so the file
-- is removed from storage too. The API works through this list, retrying until the file is gone.
create table storage_orphans (
  storage_key text primary key,
  queued_at timestamptz not null default now(),
  attempts int not null default 0
);

-- security definer: the queue has no policy for anyone, so the trigger must run with its owner's rights. Otherwise a staff
-- member allowed to delete an attachment through a client-authorized API would be refused, or worse, the file forgotten.
create function queue_attachment_file_for_deletion() returns trigger as $$
begin
  insert into public.storage_orphans (storage_key) values (old.storage_key) on conflict do nothing;
  return old;
end;
$$ language plpgsql security definer set search_path = public, pg_temp;

create trigger inquiry_attachments_deleted after delete on inquiry_attachments
  for each row execute function queue_attachment_file_for_deletion();

alter table inquiry_attachments enable row level security;
alter table storage_orphans enable row level security;

-- Staff who handle leads can see that a file exists; only owners and admins can change or erase. storage_orphans has no policy
-- at all: only the API's own server-side connection can use it.
create policy staff_read_attachments on inquiry_attachments for select
  using (is_staff(array['owner','admin','sales']::admin_role[]));
create policy admin_all_attachments on inquiry_attachments for all
  using (is_staff(array['owner','admin']::admin_role[])) with check (is_staff(array['owner','admin']::admin_role[]));

commit;
