-- Test data for the e2e stack. Safe to run on the throwaway database that start-stack.sh creates; never on a real one.
insert into auth.users (email) values ('e2e-owner@test.local'), ('e2e-admin@test.local'), ('e2e-sales@test.local'), ('e2e-editor@test.local'), ('e2e-inactive@test.local'), ('e2e-client@test.local'), ('e2e-newhire@test.local');
insert into profiles (id, full_name, role, is_active)
  select id, 'E2E ' || split_part(split_part(email, '@', 1), '-', 2), split_part(split_part(email, '@', 1), '-', 2)::admin_role, true
  from auth.users where email in ('e2e-owner@test.local', 'e2e-admin@test.local', 'e2e-sales@test.local', 'e2e-editor@test.local');
-- e2e-newhire has a login but no staff profile yet: the API contract test gives it one through the team endpoint.
-- a deactivated staff member, and a signed-in person who has no staff profile at all (like a client or a stranger with a valid login)
insert into profiles (id, full_name, role, is_active) select id, 'E2E inactive', 'sales', false from auth.users where email = 'e2e-inactive@test.local';
insert into articles (slug, title, excerpt, body_md, status, publish_at) values
  ('e2e-secure-client-portals', 'Building secure client portals', 'Access control for client portals.',
   E'A client portal needs strong access control, audit trails and careful document sharing.\n\n## Why it matters\n\nPortals hold sensitive files.', 'published', now() - interval '1 day'),
  ('e2e-hidden-draft', 'A draft that must stay hidden', 'Draft.', 'Draft body.', 'draft', null);

-- Client portal (phase 3). A project manager, five client accounts and two client organizations with one project each.
--   ca = approver and cm = member of "E2E Client A"; cb = member of "E2E Client B";
--   cnew has a login but no organization (invitation tests); cout has a login but no organization and is never invited.
insert into auth.users (email) values ('e2e-pm@test.local'), ('e2e-ca@test.local'), ('e2e-cm@test.local'), ('e2e-cb@test.local'), ('e2e-cnew@test.local'), ('e2e-cout@test.local');
insert into profiles (id, full_name, role, is_active) select id, 'E2E project manager', 'project_manager', true from auth.users where email = 'e2e-pm@test.local';
insert into client_accounts (id, full_name)
  select id, case email when 'e2e-ca@test.local' then 'Alex Approver' when 'e2e-cm@test.local' then 'Maya Member' else 'Ben Other' end
  from auth.users where email in ('e2e-ca@test.local', 'e2e-cm@test.local', 'e2e-cb@test.local');
insert into organizations (name, slug) values ('E2E Client A', 'e2e-client-a'), ('E2E Client B', 'e2e-client-b');
insert into organization_members (org_id, user_id, role)
  select o.id, u.id, r.role::client_role
  from (values ('e2e-client-a', 'e2e-ca@test.local', 'approver'), ('e2e-client-a', 'e2e-cm@test.local', 'member'), ('e2e-client-b', 'e2e-cb@test.local', 'member')) r(slug, email, role)
  join organizations o on o.slug = r.slug join auth.users u on u.email = r.email;
insert into client_projects (org_id, name, summary, status, starts_on, target_date, manager_id)
  select o.id, p.name, p.summary, 'active', current_date - 30, current_date + 60, (select id from auth.users where email = 'e2e-pm@test.local')
  from (values ('e2e-client-a', 'E2E Website Rebuild', 'Rebuilding the public website for faster pages and a clearer journey.'), ('e2e-client-b', 'E2E Other Client Project', 'Belongs to a different client and must never be visible to client A.')) p(slug, name, summary)
  join organizations o on o.slug = p.slug;
insert into project_milestones (project_id, title, description, status, requires_approval, sort_order, due_on)
  select p.id, m.title, m.description, m.status::milestone_status, m.requires, m.sort, current_date + m.days
  from (values
    ('E2E Website Rebuild', 'E2E Design sign-off', 'Review the page designs and approve them.', 'awaiting_approval', true, 10, 7),
    ('E2E Website Rebuild', 'E2E Build', 'Build the pages.', 'in_progress', false, 20, 30),
    ('E2E Website Rebuild', 'E2E Launch', 'Go live.', 'upcoming', false, 30, 55),
    ('E2E Other Client Project', 'E2E Other sign-off', 'Not for client A.', 'awaiting_approval', true, 10, 7)
  ) m(project, title, description, status, requires, sort, days) join client_projects p on p.name = m.project;
insert into project_updates (project_id, title, body, published_at)
  select p.id, u.title, u.body, u.published
  from (values
    ('E2E Website Rebuild', 'E2E Kickoff complete', 'We held the kickoff and agreed the scope.', now() - interval '3 days'),
    ('E2E Website Rebuild', 'E2E Internal draft', 'DRAFT-ONLY-TEXT: not for clients yet.', null::timestamptz)
  ) u(project, title, body, published) join client_projects p on p.name = u.project;
