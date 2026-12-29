# Administration

The admin area lives at `/admin` (web) and `/api/v1/admin` (API). It is for authorized staff only.

## Clients (owners, admins and project managers)

Under **Clients** you add a client organization, invite people by email (a member can view; an approver can also approve milestones), and add projects with milestones and progress updates. Details and the access rules are in `docs/portal.md`. Things to know:

- The invitation link is shown **once**, when you create it (and emailed if email is set up). If you lose it, withdraw the invitation and send a new one.
- Removing someone's access, or archiving an organization, takes effect on their very next click.
- A progress update is a **draft** until you publish it; clients never see drafts. You can take a published update back to draft.
- When a client approves a milestone it becomes a locked record: you cannot change or delete it.

## Roles

| Role | Leads, reports, consultations, priority overrides, AI drafts | Export leads | Assign leads | Scoring, availability, assistant provider | Manage team | Articles, projects, products, services, industries, questions, technology |
|---|---|---|---|---|---|---|
| owner | yes | yes | anyone | yes | everyone | yes |
| admin | yes | yes | anyone | yes | editors and sales | yes |
| sales | yes | no | themselves only | no | no | no |
| editor | no | no | no | no | no | yes |

Saved assistant conversations (only present when `ASSISTANT_RETENTION_DAYS` is set, see `docs/ai.md`): owner, admin and sales can read them, and every time one is opened it is written to the audit log (the record holds the message count, never the text). Only owner and admin can erase one. Editors have no access.

**Attached files** (only when file attachments are on): owner, admin and sales can download the files a visitor attached to an inquiry; every download is written to the lead's activity list, naming the person but never the file name. Only owner and admin can erase one (permanently, with a confirmation). Editors cannot see them. Files come from strangers: they are only ever sent as downloads that cannot run, and file names are shown as plain text, but open them with the care you would give any email attachment.

**Picture library** (*Pictures*, only when file storage is on): owner, admin and editor can add PNG or JPEG pictures, change their descriptions, and erase them. Every picture needs a description (3 to 200 characters) for people who cannot see it and for search engines. Hidden data in photos, such as where they were taken, is removed automatically. In the editors, the *Add from the picture library* button next to a project's or product's Images, a product's Logo and an article's text adds the picture for you (in an article it goes where your cursor is). A picture that a page still shows cannot be erased; you are told which page, and nothing is deleted. Adding, describing and erasing are written to the activity log. Sales and other roles cannot use the library.

Roles come from the `profiles` table, looked up on every request. Role claims inside a token are ignored. A valid login with no active profile is signed in but can do nothing ("no access").

## Managing site content

Owners, admins and editors can manage four kinds of content from the admin area: **Services**, **Industries**, **Questions** and **Technology**. The public website reads them through the API, and a change shows on the website at once.

| | What it controls | Good to know |
|---|---|---|
| Services | The services overview, every service page, the home page cards, the footer, the inquiry form's service list | A service has a category (a new name creates a new group), a summary, the problem, how we help, what we deliver, technologies, and an order. **Featured** services appear on the home page. If none is featured, the home page shows them all rather than an empty grid. Every published service appears on the services page. |
| Industries | The industries overview and each industry page | Link related services by their web addresses (they must exist). An industry lists only the services that are published right now. |
| Questions | The questions on service pages and the contact page | Leave the service empty for a general question (shown on the contact page). A question about a service shows only while that service is published. |
| Technology | The technology groups on the home page | Names that differ only in capitals or punctuation count as the same. A group appears in the order of its first technology. |

Rules the editor enforces:

- **Publishing a service needs the problem, the solution and at least one deliverable**, because the service page promises them. A draft needs only a name, a category and a summary.
- **Nothing is deleted.** Set the status to archived to take something off the website. This keeps old links from turning into mysteries and keeps the audit trail intact.
- **Renaming a service's web address** also updates the industries that link to it, but old links to the page will stop working (they return a "not found" page).
- Everything saved is recorded in the audit log (who, what, when, and the previous status). The text itself is never copied into the log.
- Write only what you can stand behind. The brief for this site forbids invented clients, results, prices, timelines and certifications, and security work is described only as authorized and defensive.

How the website treats this content:

- The starting text was loaded by database migration `0009`. After that the database is the source of truth.
- If the API cannot be reached, **or answers with an empty list**, the website shows the built-in defaults (`apps/web/src/data`), so the site never goes blank. The side effect: archiving every service does not empty the site, it brings the defaults back.
- The explorer on the home page ("What do you need?") suggests services from a fixed list of challenges. If staff archive or rename the services it suggests, it falls back to a link to the services page. A service you add yourself is on the services page and in the footer but is not suggested by the explorer.
- The AI assistant works from its own approved knowledge, not from this content (see `docs/ai.md`).

## How requests are protected

1. Staff sign in with Supabase Auth. The web server stores the access token in an `httpOnly`, `SameSite=Strict`, `Secure` (in production) cookie. Page scripts cannot read it.
2. Every admin page and every browser call goes to the Go API with that token as a bearer token. The API verifies signature, expiry and audience, then checks the staff profile and role.
3. Browser writes go through `/api/admin/*`, which also requires a same-origin request carrying `X-Requested-With: pm-admin`, so other websites cannot trigger changes.
4. Middleware only redirects signed-out visitors and refreshes tokens. It is not the security boundary.
5. Changes to leads and content are written to `audit_logs` with who, what and when. Note text and article text are never copied into the audit log. Lead exports are always audited with the row count and filters used.
6. CSV exports neutralize spreadsheet formulas and leave out free-text messages.
7. Everything visitors typed is displayed as plain text.

## Connecting a Supabase project

1. Create a project. Run the migrations in `database/migrations` in order (SQL editor or Supabase CLI). Do NOT run `database/tests/supabase_stub.sql`; that is only for local databases.
2. Auth settings: turn off public sign-ups. Staff accounts should be invited from the dashboard.
3. Set these on the **web** server: `SUPABASE_URL`, `SUPABASE_ANON_KEY`.
4. Set these on the **API** server: `DATABASE_URL` (server-side connection string), and either `SUPABASE_JWKS_URL` (projects using asymmetric signing keys; the URL is `<project url>/auth/v1/.well-known/jwks.json`) or `SUPABASE_JWT_SECRET` (legacy shared secret). Optionally set `SUPABASE_JWT_ISSUER` to `<project url>/auth/v1`. Check your project's Auth and API settings for the exact values.
5. Create the first owner. Invite the person in Supabase Auth, copy their user id, then run:

```sql
insert into profiles (id, full_name, role) values ('<auth user id>', 'Full Name', 'owner');
```

6. Add other staff the same way with role `admin`, `sales`, `editor` or `project_manager`. Set `is_active = false` to cut off access immediately. The API checks this on every request.

## Local development without Supabase

Set `API_ENV=development`, `ADMIN_DEV_LOGIN=true` and a `SUPABASE_JWT_SECRET` of at least 32 characters on the API, and `ADMIN_DEV_LOGIN=true` on the web app. Leave `SUPABASE_URL` empty. The sign-in page then asks for an email only, for an existing staff profile. The API refuses to start with `ADMIN_DEV_LOGIN=true` in any other environment, and the web app ignores it in production builds.

Create a local staff member:

```sql
insert into auth.users (email) values ('you@example.com') returning id;  -- local stub table only
insert into profiles (id, full_name, role) values ('<that id>', 'You', 'owner');
```

## Lead intelligence

Leads show a priority (High, Medium, Low) with the score and a plain-language explanation, can be filtered and sorted by it, and can be overridden with a reason. Owners and admins tune the scoring on **Scoring**. Everyone who works leads gets **Reports** and an AI-drafted summary and follow-up. See `docs/lead-intelligence.md`.

## Team

**Admin > Team** (owners and admins) shows everyone with staff access, their role, whether they are active and when they were last active.

- **Adding someone:** first invite them in Supabase (Authentication) so they have a sign-in account, then give them access here with the email they sign in with and a role. This screen never handles passwords.
- **Changing or removing access** takes effect on the person's very next request, with no need for them to sign out.
- **Rules that prevent mistakes:** nobody can change their own role or deactivate themselves; admins can only manage editors, sales staff and project managers and can only hand out those roles; only owners manage admins and owners; there must always be at least one active owner (this holds even for two requests made at the same moment).
- Every addition and change is audit-logged with the before and after.
- The very first owner still has to be created with the SQL in the setup steps above, because nobody has access to this screen yet.

## Where leads come from

The lead list and lead page show the source: Website form, Project builder, Assistant brief (a brief the chat assistant prepared and the visitor reviewed and submitted), or Consultation booking. A "Consultation" tag means the visitor asked for a consultation.

## AI assistant controls

Owners and admins get an **Assistant** page showing which provider is active, each provider's state, today's usage against the daily cap, and a button to switch provider. See `docs/ai.md`.

## Not built yet

- Multi-factor authentication prompts (Supabase supports TOTP; the sign-in screen does not handle the second step yet).
- Lead priority scoring (Phase 2).
- Pictures from other places still work as full `https://` links. The library is for pictures you upload yourself.
- The login rate limit is per server instance. Put a shared limiter (for example at the CDN) in front for production.

## Deleting leads and follow-up reminders

- Owners and admins can permanently delete a lead from its page. Its notes, history, brief, consent record, consultations and files go with it. Emails already sent and database backups are not touched.
- When a follow-up date passes, the assigned person (or the notification recipients) is emailed once, checked every 15 minutes. Run migration 0015 first. Past-due leads that already exist are reminded on the first run.
