-- 0011_media_library.sql: pictures that staff publish on the website (article pictures, portfolio and product images, logos, author photos).
--
-- The `media` table has existed since the first migration but nothing used it. It now holds one row per uploaded picture. The file is kept
-- in the same private storage as inquiry attachments and is served to the public only through the API (`GET /api/v1/media/{id}`), which
-- checks the row first. Staff upload through the admin area; every picture needs a description (alt text); metadata such as the place
-- a photo was taken is removed before it is stored. Deleting a picture queues its stored file for removal, as with attachments.
--
-- The checks below are NOT VALID on purpose: they apply to every new or changed row, and leave any row an earlier release may have
-- written by hand alone (the application never wrote to this table before).
begin;

alter table media
  add column display_name text,
  add column kind text,
  add column sha256 text,
  add column width int,
  add column height int;

alter table media
  add constraint media_alt_chk check (alt_text is not null and char_length(alt_text) between 3 and 200) not valid,
  add constraint media_kind_chk check (kind in ('png', 'jpeg')) not valid,
  add constraint media_mime_chk check (mime_type in ('image/png', 'image/jpeg')) not valid,
  add constraint media_size_chk check (size_bytes > 0 and size_bytes <= 16777216) not valid,
  add constraint media_name_chk check (display_name is not null and char_length(display_name) between 1 and 120) not valid,
  add constraint media_sha_chk check (sha256 ~ '^[a-f0-9]{64}$') not valid,
  add constraint media_dims_chk check (width between 1 and 12000 and height between 1 and 12000) not valid,
  add constraint media_key_chk check (storage_path ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.(png|jpg)$') not valid;

create index media_created on media (created_at desc, id);

-- Same rule as for attachments: however a picture's row disappears, its stored file is queued for removal.
create function queue_media_file_for_deletion() returns trigger as $$
begin
  insert into public.storage_orphans (storage_key) values (old.storage_path) on conflict do nothing;
  return old;
end;
$$ language plpgsql security definer set search_path = public, pg_temp;

create trigger media_deleted after delete on media
  for each row execute function queue_media_file_for_deletion();

commit;
