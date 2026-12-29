-- Run after migrations. Fails loudly (ON_ERROR_STOP) if public access rules are wrong.
\set ON_ERROR_STOP on
begin;
insert into services (slug, title, summary, status) values ('t-pub','Pub','A published service','published'), ('t-draft','Draft','A draft service','draft');
insert into industries (slug, name, summary, status) values ('t-ind-pub','Pub','A published industry','published'), ('t-ind-draft','Draft','A draft industry','draft');
insert into faqs (service_id, question, answer, status) select id, 'Visible question about a live service?', 'An answer.', 'published' from services where slug = 't-pub';
insert into faqs (service_id, question, answer, status) select id, 'Published, but its service is a draft?', 'An answer.', 'published' from services where slug = 't-draft';
insert into faqs (service_id, question, answer, status) values (null, 'A published general question?', 'An answer.', 'published'), (null, 'A draft general question?', 'An answer.', 'draft');
insert into technologies (slug, name, category, status) values ('t-tech-pub', 'TechPub', 'Test', 'published'), ('t-tech-draft', 'TechDraft', 'Test', 'draft');
insert into products (slug, name, category, status) values ('t-prod-pub','P','x','published'), ('t-prod-draft','D','x','draft');
insert into articles (slug, title, body_md, status, publish_at) values
  ('t-art-live','L','b','published', now() - interval '1 day'),
  ('t-art-future','F','b','published', now() + interval '1 day'),
  ('t-art-sched-future','S','b','scheduled', now() + interval '1 day'),
  ('t-art-draft','D','b','draft', null);
insert into project_inquiries (reference, full_name, email, description, consent_at)
  values ('PM-TEST','T','t@example.com','desc desc desc desc desc', now());

insert into lead_status_history (inquiry_id, to_status) select id, 'new' from project_inquiries where reference = 'PM-TEST';
insert into consultation_requests (reference, full_name, email, timezone, preferred_start) values ('PC-TEST','T','t@example.com','UTC', now() + interval '1 day');
insert into assistant_conversations (session_id, expires_at, message_count) values ('rlscheck_session_00000000000', now() + interval '1 day', 1);
insert into assistant_messages (conversation_id, role, content) select id, 'visitor', 'hello' from assistant_conversations where session_id = 'rlscheck_session_00000000000';
insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, inquiry_id, claimed_at, expires_at)
  select '11111111-2222-4333-8444-555555555555.pdf', 'attached.pdf', 'pdf', 'application/pdf', 10, repeat('a', 64), id, now(), now() + interval '1 hour' from project_inquiries where reference = 'PM-TEST';
insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, expires_at)
  values ('66666666-7777-4888-8999-aaaaaaaaaaaa.png', 'waiting.png', 'png', 'image/png', 10, repeat('b', 64), now() + interval '1 hour');
insert into storage_orphans (storage_key) values ('bbbbbbbb-cccc-4ddd-8eee-ffffffffffff.pdf');
grant select on all tables in schema public to anon;
set local role anon;

do $$ begin
  if (select count(*) from services where slug like 't-%') <> 1 then raise exception 'anon should see only the published service'; end if;
  if (select count(*) from industries where slug like 't-ind-%') <> 1 then raise exception 'anon should see only the published industry'; end if;
  if (select count(*) from faqs where question like 'Visible question%') <> 1 then raise exception 'anon should see a question about a live service'; end if;
  if (select count(*) from faqs where question like 'Published, but its service%') <> 0 then raise exception 'anon must not see a question whose service is a draft'; end if;
  if (select count(*) from faqs where question like '%general question?') <> 1 then raise exception 'anon should see only the published general question'; end if;
  if (select count(*) from technologies where slug like 't-tech-%') <> 1 then raise exception 'anon should see only the published technology'; end if;
  if (select count(*) from service_categories) < 1 then raise exception 'anon should see service categories'; end if;
  begin insert into services (slug, title, summary, status) values ('t-anon-write', 'Nope', 'Should never be written', 'published'); raise exception 'anon wrote a service'; exception when insufficient_privilege then null; end;
  begin update industries set name = 'Hacked' where slug = 't-ind-pub'; if found then raise exception 'anon changed an industry'; end if; exception when insufficient_privilege then null; end;
  begin delete from faqs where service_id is null; if found then raise exception 'anon deleted a question'; end if; exception when insufficient_privilege then null; end;
  if (select count(*) from project_inquiries) <> 0 then raise exception 'anon must not read inquiries'; end if;
  if (select count(*) from products where slug like 't-prod-%') <> 1 then raise exception 'anon must see only the published product'; end if;
  if (select count(*) from articles where slug like 't-art-%') <> 1 then raise exception 'anon must see only the live article (not future, scheduled-future or draft)'; end if;
  if (select count(*) from consultation_requests) <> 0 then raise exception 'anon must not read consultations'; end if;
  if (select count(*) from lead_status_history) <> 0 then raise exception 'anon must not read lead status history'; end if;
  if (select count(*) from project_inquiries where priority_score is not null or priority_override is not null) <> 0 then raise exception 'anon must not read lead priorities'; end if;
  if (select count(*) from project_briefs) <> 0 then raise exception 'anon must not read briefs'; end if;
  if (select count(*) from assistant_conversations) <> 0 then raise exception 'anon must not read saved assistant conversations'; end if;
  if (select count(*) from assistant_messages) <> 0 then raise exception 'anon must not read saved assistant messages'; end if;
  if (select count(*) from inquiry_attachments) <> 0 then raise exception 'anon must not read attached files, attached or still waiting'; end if;
  if (select count(*) from storage_orphans) <> 0 then raise exception 'anon must not read the file removal queue'; end if;
  begin insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, expires_at) values ('cccccccc-dddd-4eee-8fff-000000000000.pdf', 'x.pdf', 'pdf', 'application/pdf', 1, repeat('c', 64), now()); raise exception 'anon recorded an attachment'; exception when insufficient_privilege then null; end;
  begin delete from inquiry_attachments; if found then raise exception 'anon deleted attachments'; end if; exception when insufficient_privilege then null; end;
  if (select count(*) from audit_logs) <> 0 then raise exception 'anon must not read audit logs'; end if;
  if (select count(*) from profiles) <> 0 then raise exception 'anon must not read profiles'; end if;
end $$;

reset role;

-- Staff: sales may see that a file exists but never delete it, editors see nothing, admins may delete, and an admin's delete
-- queues the stored file for removal even though no one has a policy on the queue.
insert into auth.users (id, email) values ('aaaaaaaa-0000-4000-8000-000000000001', 'rls-sales@test.local'), ('aaaaaaaa-0000-4000-8000-000000000002', 'rls-editor@test.local'), ('aaaaaaaa-0000-4000-8000-000000000003', 'rls-admin@test.local');
insert into profiles (id, full_name, role, is_active) values ('aaaaaaaa-0000-4000-8000-000000000001', 'S', 'sales', true), ('aaaaaaaa-0000-4000-8000-000000000002', 'E', 'editor', true), ('aaaaaaaa-0000-4000-8000-000000000003', 'A', 'admin', true);
grant select, delete on inquiry_attachments to authenticated;
do $$
declare seen int; gone int;
begin
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000001', true);
  set local role authenticated;
  select count(*) into seen from inquiry_attachments where display_name = 'attached.pdf';
  delete from inquiry_attachments where display_name = 'attached.pdf'; get diagnostics gone = row_count;
  reset role;
  if seen <> 1 then raise exception 'sales should see an attached file'; end if;
  if gone <> 0 then raise exception 'sales must not delete attached files'; end if;

  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000002', true);
  set local role authenticated;
  select count(*) into seen from inquiry_attachments;
  reset role;
  if seen <> 0 then raise exception 'editors must not see attached files'; end if;

  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000003', true);
  set local role authenticated;
  delete from inquiry_attachments where display_name = 'attached.pdf'; get diagnostics gone = row_count;
  reset role;
  if gone <> 1 then raise exception 'an admin should be able to delete an attached file'; end if;
  if (select count(*) from storage_orphans where storage_key = '11111111-2222-4333-8444-555555555555.pdf') <> 1 then raise exception 'deleting an attachment must queue its stored file for removal'; end if;
end $$;

-- Pictures: the public sees no row (pictures are served by the API, which looks them up first), sales and clients see nothing, editors
-- manage them, and an editor's delete queues the stored file for removal even though nobody has a policy on the queue.
insert into media (storage_path, display_name, alt_text, kind, mime_type, size_bytes, sha256, width, height)
  values ('dddddddd-eeee-4fff-8000-111111111111.png', 'pic.png', 'A test picture', 'png', 'image/png', 10, repeat('d', 64), 5, 5);
grant select, delete on media to authenticated, anon;
do $$
declare seen int; gone int;
begin
  perform set_config('request.jwt.claim.sub', '', true); -- nobody is signed in (the earlier checks left a staff id behind)
  set local role anon;
  select count(*) into seen from media;
  reset role;
  if seen <> 0 then raise exception 'anon must not read the picture table'; end if;

  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000001', true); -- sales
  set local role authenticated;
  select count(*) into seen from media;
  delete from media; get diagnostics gone = row_count;
  reset role;
  if seen <> 0 or gone <> 0 then raise exception 'sales must neither see nor delete pictures'; end if;

  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000002', true); -- editor
  set local role authenticated;
  select count(*) into seen from media;
  delete from media where display_name = 'pic.png'; get diagnostics gone = row_count;
  reset role;
  if seen <> 1 then raise exception 'an editor should see pictures'; end if;
  if gone <> 1 then raise exception 'an editor should be able to delete a picture'; end if;
  if (select count(*) from storage_orphans where storage_key = 'dddddddd-eeee-4fff-8000-111111111111.png') <> 1 then raise exception 'deleting a picture must queue its stored file for removal'; end if;
end $$;

-- Company details and notification recipients live in site_settings: only owners and admins may touch them. The public website
-- reads the company details through the API (which re-checks every value), never straight from the table. For everyone else the
-- database either shows no rows or refuses outright; both count as "cannot see and cannot change".
-- Today no client role has any grant on this table (so even admins can only reach it through the API). To keep the POLICY itself
-- honest in case a grant is ever added, the grant below is made temporarily; the transaction is rolled back at the end.
grant select, update on site_settings to anon, authenticated;
insert into site_settings (key, value) values ('company', '{"email":"t@example.com"}'), ('notifications', '{"recipients":["t@example.com"]}')
  on conflict (key) do update set value = excluded.value;
do $$
declare seen int; changed int;
begin
  -- anon
  set local role anon;
  begin select count(*) into seen from site_settings where key in ('company', 'notifications'); exception when insufficient_privilege then seen := 0; end;
  begin update site_settings set value = '{"email":"changed@example.com"}' where key = 'company'; get diagnostics changed = row_count; exception when insufficient_privilege then changed := 0; end;
  reset role;
  if seen <> 0 then raise exception 'anon: expected to see 0 site settings, saw %', seen; end if;
  if changed <> 0 then raise exception 'anon: expected to change 0, changed %', changed; end if;

  -- sales staff
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000001', true); -- sales staff
  set local role authenticated;
  begin select count(*) into seen from site_settings where key in ('company', 'notifications'); exception when insufficient_privilege then seen := 0; end;
  begin update site_settings set value = '{"email":"changed@example.com"}' where key = 'company'; get diagnostics changed = row_count; exception when insufficient_privilege then changed := 0; end;
  reset role;
  if seen <> 0 then raise exception 'sales staff: expected to see 0 site settings, saw %', seen; end if;
  if changed <> 0 then raise exception 'sales staff: expected to change 0, changed %', changed; end if;

  -- editor
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000002', true); -- editor
  set local role authenticated;
  begin select count(*) into seen from site_settings where key in ('company', 'notifications'); exception when insufficient_privilege then seen := 0; end;
  begin update site_settings set value = '{"email":"changed@example.com"}' where key = 'company'; get diagnostics changed = row_count; exception when insufficient_privilege then changed := 0; end;
  reset role;
  if seen <> 0 then raise exception 'editor: expected to see 0 site settings, saw %', seen; end if;
  if changed <> 0 then raise exception 'editor: expected to change 0, changed %', changed; end if;

  -- admin
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000003', true); -- admin
  set local role authenticated;
  begin select count(*) into seen from site_settings where key in ('company', 'notifications'); exception when insufficient_privilege then seen := 0; end;
  begin update site_settings set value = '{"email":"changed@example.com"}' where key = 'company'; get diagnostics changed = row_count; exception when insufficient_privilege then changed := 0; end;
  reset role;
  if seen <> 2 then raise exception 'admin: expected to see 2 site settings, saw %', seen; end if;
  if changed <> 1 then raise exception 'admin: expected to change 1, changed %', changed; end if;
end $$;

-- ============================================================================================================================
-- Client portal: tenant isolation. Every kind of person is tested against every portal table.
-- Fixtures: organizations A and B (active), C (archived), D (active, its only member has a deactivated account).
-- Project updates in A: one published, one draft, one scheduled for the future. Clients must only ever see the published one.
-- No client role has a table grant, so one is made here temporarily; the transaction is rolled back at the end.
-- ============================================================================================================================
grant select, update on organizations, organization_members, client_invitations, client_accounts, client_projects, project_milestones, project_updates to anon, authenticated;
insert into auth.users (id, email) values
  ('bbbbbbbb-0000-4000-8000-000000000001', 'rls-a1@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000002', 'rls-a2@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000003', 'rls-a3@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000004', 'rls-b1@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000005', 'rls-c1@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000006', 'rls-dead@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000007', 'rls-outsider@test.local'),
  ('bbbbbbbb-0000-4000-8000-000000000008', 'rls-pm@test.local');
insert into profiles (id, full_name, role, is_active) values ('bbbbbbbb-0000-4000-8000-000000000008', 'PM', 'project_manager', true);
insert into client_accounts (id, full_name, is_active) values
  ('bbbbbbbb-0000-4000-8000-000000000001', 'A One', true), ('bbbbbbbb-0000-4000-8000-000000000002', 'A Two', true), ('bbbbbbbb-0000-4000-8000-000000000003', 'A Three', true),
  ('bbbbbbbb-0000-4000-8000-000000000004', 'B One', true), ('bbbbbbbb-0000-4000-8000-000000000005', 'C One', true), ('bbbbbbbb-0000-4000-8000-000000000006', 'Dead', false);
insert into organizations (id, name, slug, status) values
  ('cccccccc-0000-4000-8000-00000000000a', 'Org A', 'org-a', 'active'), ('cccccccc-0000-4000-8000-00000000000b', 'Org B', 'org-b', 'active'),
  ('cccccccc-0000-4000-8000-00000000000c', 'Org C', 'org-c', 'archived'), ('cccccccc-0000-4000-8000-00000000000d', 'Org D', 'org-d', 'active');
insert into organization_members (org_id, user_id, role, is_active) values
  ('cccccccc-0000-4000-8000-00000000000a', 'bbbbbbbb-0000-4000-8000-000000000001', 'member', true),
  ('cccccccc-0000-4000-8000-00000000000a', 'bbbbbbbb-0000-4000-8000-000000000002', 'approver', true),
  ('cccccccc-0000-4000-8000-00000000000a', 'bbbbbbbb-0000-4000-8000-000000000003', 'member', false),
  ('cccccccc-0000-4000-8000-00000000000b', 'bbbbbbbb-0000-4000-8000-000000000004', 'member', true),
  ('cccccccc-0000-4000-8000-00000000000c', 'bbbbbbbb-0000-4000-8000-000000000005', 'member', true),
  ('cccccccc-0000-4000-8000-00000000000d', 'bbbbbbbb-0000-4000-8000-000000000006', 'member', true);
insert into client_invitations (org_id, email, token_hash, expires_at) values
  ('cccccccc-0000-4000-8000-00000000000a', 'new@test.local', repeat('a', 64), now() + interval '7 days');
insert into client_projects (id, org_id, name) values
  ('dddddddd-0000-4000-8000-00000000000a', 'cccccccc-0000-4000-8000-00000000000a', 'Project A'),
  ('dddddddd-0000-4000-8000-00000000000b', 'cccccccc-0000-4000-8000-00000000000b', 'Project B'),
  ('dddddddd-0000-4000-8000-00000000000c', 'cccccccc-0000-4000-8000-00000000000c', 'Project C'),
  ('dddddddd-0000-4000-8000-00000000000d', 'cccccccc-0000-4000-8000-00000000000d', 'Project D');
insert into project_milestones (project_id, title, requires_approval, status) values
  ('dddddddd-0000-4000-8000-00000000000a', 'A design sign-off', true, 'awaiting_approval'),
  ('dddddddd-0000-4000-8000-00000000000a', 'A build', false, 'upcoming'),
  ('dddddddd-0000-4000-8000-00000000000b', 'B kickoff', false, 'in_progress');
insert into project_updates (project_id, title, body, published_at) values
  ('dddddddd-0000-4000-8000-00000000000a', 'A published', 'Visible to A', now() - interval '1 day'),
  ('dddddddd-0000-4000-8000-00000000000a', 'A draft', 'Not yet published', null),
  ('dddddddd-0000-4000-8000-00000000000a', 'A scheduled', 'Goes live later', now() + interval '1 day'),
  ('dddddddd-0000-4000-8000-00000000000b', 'B published', 'Visible to B', now() - interval '1 day');
do $$
declare n int;
begin
  -- anon (no signed-in identity at all: clear anything an earlier check left set in this transaction)
  perform set_config('request.jwt.claim.sub', '', true);
  set local role anon;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- a1
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000001', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 1 then reset role; raise exception 'a1: expected to see 1 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 2 then reset role; raise exception 'a1: expected to see 2 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'a1: expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 1 then reset role; raise exception 'a1: expected to see 1 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 1 then reset role; raise exception 'a1: expected to see 1 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 2 then reset role; raise exception 'a1: expected to see 2 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 1 then reset role; raise exception 'a1: expected to see 1 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- a2
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000002', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 1 then reset role; raise exception 'a2: expected to see 1 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 2 then reset role; raise exception 'a2: expected to see 2 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'a2: expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 1 then reset role; raise exception 'a2: expected to see 1 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 1 then reset role; raise exception 'a2: expected to see 1 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 2 then reset role; raise exception 'a2: expected to see 2 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 1 then reset role; raise exception 'a2: expected to see 1 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- b1
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000004', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'b1: expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- a3 (membership removed)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000003', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 1 then reset role; raise exception 'a3 (membership removed): expected to see 1 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- c1 (organization archived)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000005', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 1 then reset role; raise exception 'c1 (organization archived): expected to see 1 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- dead (account deactivated)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000006', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- outsider (signed in, no organization)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000007', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- sales
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000001', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- editor
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000002', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- admin
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000003', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 4 then reset role; raise exception 'admin: expected to see 4 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 6 then reset role; raise exception 'admin: expected to see 6 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 1 then reset role; raise exception 'admin: expected to see 1 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 6 then reset role; raise exception 'admin: expected to see 6 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 4 then reset role; raise exception 'admin: expected to see 4 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 3 then reset role; raise exception 'admin: expected to see 3 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 4 then reset role; raise exception 'admin: expected to see 4 row(s) of project_updates, saw %', n; end if;
  reset role;
  -- pm
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000008', true);
  set local role authenticated;
  execute 'select count(*) from organizations' into n;
  if n <> 4 then reset role; raise exception 'pm: expected to see 4 row(s) of organizations, saw %', n; end if;
  execute 'select count(*) from organization_members' into n;
  if n <> 6 then reset role; raise exception 'pm: expected to see 6 row(s) of organization_members, saw %', n; end if;
  execute 'select count(*) from client_invitations' into n;
  if n <> 1 then reset role; raise exception 'pm: expected to see 1 row(s) of client_invitations, saw %', n; end if;
  execute 'select count(*) from client_accounts' into n;
  if n <> 6 then reset role; raise exception 'pm: expected to see 6 row(s) of client_accounts, saw %', n; end if;
  execute 'select count(*) from client_projects' into n;
  if n <> 4 then reset role; raise exception 'pm: expected to see 4 row(s) of client_projects, saw %', n; end if;
  execute 'select count(*) from project_milestones' into n;
  if n <> 3 then reset role; raise exception 'pm: expected to see 3 row(s) of project_milestones, saw %', n; end if;
  execute 'select count(*) from project_updates' into n;
  if n <> 4 then reset role; raise exception 'pm: expected to see 4 row(s) of project_updates, saw %', n; end if;
  reset role;

  -- Direct changes. Clients never write (approval goes through the API); sales and editors cannot; project managers can.
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000002', true); -- an approver
  set local role authenticated;
  update project_milestones set status = 'approved', approved_at = now() where title = 'A design sign-off'; get diagnostics n = row_count;
  update client_projects set name = 'Hacked' where id = 'dddddddd-0000-4000-8000-00000000000a';
  reset role;
  if n <> 0 then raise exception 'an approver must not approve by writing to the table directly'; end if;
  if exists (select 1 from client_projects where name = 'Hacked') then raise exception 'a client changed a project'; end if;
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000001', true); -- sales
  set local role authenticated;
  update client_projects set name = 'Hacked' where id = 'dddddddd-0000-4000-8000-00000000000a'; get diagnostics n = row_count;
  reset role;
  if n <> 0 then raise exception 'sales staff must not change client projects'; end if;
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000008', true); -- project manager
  set local role authenticated;
  update client_projects set name = 'Renamed by PM' where id = 'dddddddd-0000-4000-8000-00000000000a'; get diagnostics n = row_count;
  reset role;
  if n <> 1 then raise exception 'a project manager should be able to change a client project'; end if;
end $$;

-- Which clients can view which project (the helper the policies rely on).
do $$
begin
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000001', true);
  if not can_view_project('dddddddd-0000-4000-8000-00000000000a') then raise exception 'a member must view their own project'; end if;
  if can_view_project('dddddddd-0000-4000-8000-00000000000b') then raise exception 'a member must not view another organization''s project'; end if;
  if can_view_project('dddddddd-0000-4000-8000-00000000000c') then raise exception 'nobody sees a project of an archived organization'; end if;
  if can_view_project('00000000-0000-0000-0000-000000000000') then raise exception 'unknown project ids see nothing'; end if;
  perform set_config('request.jwt.claim.sub', '', true);
  if can_view_project('dddddddd-0000-4000-8000-00000000000a') then raise exception 'no one signed in sees nothing'; end if;
end $$;

-- ============================================================================================================================
-- Portal collaboration: documents, the project discussion and change requests, with the same fixtures (organizations A, B, C, D).
-- Documents in A: one shared, one staff-only, one scheduled for later. Clients may only ever see the shared one.
-- ============================================================================================================================
grant select on project_documents, project_messages, change_requests to anon, authenticated;
insert into project_documents (project_id, title, storage_key, display_name, kind, content_type, size_bytes, sha256, shared_at) values
  ('dddddddd-0000-4000-8000-00000000000a', 'A shared', 'aaaaaaaa-1111-4111-8111-aaaaaaaaaaa1.pdf', 'a.pdf', 'pdf', 'application/pdf', 10, repeat('a', 64), now() - interval '1 hour'),
  ('dddddddd-0000-4000-8000-00000000000a', 'A staff only', 'aaaaaaaa-1111-4111-8111-aaaaaaaaaaa2.pdf', 'b.pdf', 'pdf', 'application/pdf', 10, repeat('b', 64), null),
  ('dddddddd-0000-4000-8000-00000000000a', 'A scheduled', 'aaaaaaaa-1111-4111-8111-aaaaaaaaaaa3.pdf', 'c.pdf', 'pdf', 'application/pdf', 10, repeat('c', 64), now() + interval '1 day'),
  ('dddddddd-0000-4000-8000-00000000000b', 'B shared', 'aaaaaaaa-1111-4111-8111-aaaaaaaaaaa4.pdf', 'd.pdf', 'pdf', 'application/pdf', 10, repeat('d', 64), now() - interval '1 hour');
insert into project_messages (project_id, author_name, from_staff, body) values
  ('dddddddd-0000-4000-8000-00000000000a', 'PM', true, 'A hello'), ('dddddddd-0000-4000-8000-00000000000a', 'A One', false, 'A reply'),
  ('dddddddd-0000-4000-8000-00000000000b', 'B One', false, 'B only');
insert into change_requests (project_id, title, description, requested_by_name) values
  ('dddddddd-0000-4000-8000-00000000000a', 'A change', 'Please change A', 'A One'), ('dddddddd-0000-4000-8000-00000000000b', 'B change', 'Please change B', 'B One');
do $$
declare n int;
begin
  -- anon
  perform set_config('request.jwt.claim.sub', '', true);
  set local role anon;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'anon: expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- a1
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000001', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 1 then reset role; raise exception 'a1: expected to see 1 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 2 then reset role; raise exception 'a1: expected to see 2 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 1 then reset role; raise exception 'a1: expected to see 1 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- a2
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000002', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 1 then reset role; raise exception 'a2: expected to see 1 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 2 then reset role; raise exception 'a2: expected to see 2 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 1 then reset role; raise exception 'a2: expected to see 1 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- b1
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000004', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 1 then reset role; raise exception 'b1: expected to see 1 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- a3 (membership removed)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000003', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'a3 (membership removed): expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- c1 (organization archived)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000005', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'c1 (organization archived): expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- dead (account deactivated)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000006', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'dead (account deactivated): expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- outsider (signed in, no organization)
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000007', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'outsider (signed in, no organization): expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- sales
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000001', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'sales: expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- editor
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000002', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 0 then reset role; raise exception 'editor: expected to see 0 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- admin
  perform set_config('request.jwt.claim.sub', 'aaaaaaaa-0000-4000-8000-000000000003', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 4 then reset role; raise exception 'admin: expected to see 4 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 3 then reset role; raise exception 'admin: expected to see 3 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 2 then reset role; raise exception 'admin: expected to see 2 row(s) of change_requests, saw %', n; end if;
  reset role;
  -- pm
  perform set_config('request.jwt.claim.sub', 'bbbbbbbb-0000-4000-8000-000000000008', true);
  set local role authenticated;
  execute 'select count(*) from project_documents' into n;
  if n <> 4 then reset role; raise exception 'pm: expected to see 4 row(s) of project_documents, saw %', n; end if;
  execute 'select count(*) from project_messages' into n;
  if n <> 3 then reset role; raise exception 'pm: expected to see 3 row(s) of project_messages, saw %', n; end if;
  execute 'select count(*) from change_requests' into n;
  if n <> 2 then reset role; raise exception 'pm: expected to see 2 row(s) of change_requests, saw %', n; end if;
  reset role;
end $$;

rollback;
select 'RLS checks passed' as result;
