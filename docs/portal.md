# Client project portal (phase 3a foundation, 3b screens)

Clients sign in to see the projects PriMus is building for their organization: milestones, progress updates and approvals.
Round 9a built the **data model, the access model and the API**; round 9b built the **screens**: the client portal and the staff
screens for running client work. Documents, discussions, change requests and invoices are later rounds (see `docs/phases.md`).

## The screens

**Clients** (`/portal`, private: never indexed, never cached):

| Page | What it does |
|---|---|
| `/portal/login`, `/portal/signup` | Sign in or create an account. Both keep the invitation you came from and return to it |
| `/portal/accept?token=...` | Shows who invited you, for which email address and role, **before** you sign in; once signed in, asks for your name and joins you. An invalid, used, expired or withdrawn invitation gets the same plain "not valid" page |
| `/portal` | Your projects: status in words, progress, target date |
| `/portal/projects/{id}` | One project: dates, your project manager, milestones, published updates, and **Approve** (approvers only, on a milestone that is waiting). Approving is two steps and says it is recorded against your name |

**Staff** (`/admin/clients`, owners, admins and project managers): the list of client organizations; an organization page
(projects, people, settings: invite by email, change a role, remove or restore access, withdraw an invitation); and a project editor
(details and manager, milestones, progress updates with draft and publish). An approved milestone is shown as a locked record.

Sign-in uses **its own cookies** (`pm_client`, `pm_client_refresh`), never the staff ones, and the middleware checks the right one for
each area, so a staff session does not open the portal and a client session does not open the admin area. A client who is signed
out is sent to sign in and returned to the page they wanted, including an invitation. The sign-in forms post to the website's own routes
(same-origin only, rate limited); the browser never sees the API address or token.

**Referrer policy, and a bug worth remembering.** Portal pages send `Referrer-Policy: same-origin`, so the invitation secret in the
address bar is never sent to another site. The first version used `no-referrer`, and the browser tests caught what unit tests could not:
with `no-referrer` browsers send `Origin: null` on form posts, so the same-origin check refused every sign-in and sign-out. Do not change it back.

## Who is who

| Person | What they are | How they sign in | What they can reach |
|---|---|---|---|
| **Client member** | An ordinary signed-in account with a `client_accounts` row and an active membership of an organization | Supabase Auth (the same sign-in as staff) | Their own organization's projects, milestones and **published** updates |
| **Client approver** | A client member with the `approver` role | Same | Everything a member can, plus approving milestones that ask for it |
| **Project manager** | Staff role `project_manager` (new) | Same as other staff | All client organizations, projects, milestones and updates, including drafts. **No** leads and no website content |
| **Owner, admin** | Existing staff roles | Same | The same client work as a project manager, plus everything they could already do |
| **Sales, editor** | Existing staff roles | Same | Nothing in the portal |

An account is a client **or** staff, decided by which table it appears in (`client_accounts` or `profiles`). A staff token does
not open the client portal and a client token opens nothing in the staff API.

## The rule everything keeps

> A client sees and changes only what belongs to an organization they are an **active** member of, in an **active** organization,
> with an **active** account.

- Every client query goes through one definition of that rule (`memberOf` in `services/api/internal/portal/util.go`).
- Anything that is not theirs is reported as **404 "not found"**, byte for byte the same as something that does not exist, so
  ids cannot be probed. A member who tries to approve something they are not allowed to approve in *their own* organization gets
  a plain 403 explaining why.
- Removing a member, deactivating an account or archiving an organization takes effect on the **very next request**: access is
  looked up from the database every time, never cached in the token.
- Draft updates, updates scheduled for later, staff identifiers and invitation secrets are never sent to a client.

## Joining: invitations

1. Staff add the client organization, then invite someone by email with a role (`member` or `approver`).
2. The API creates a one-time secret, stores **only its SHA-256 hash**, and returns the link **once** (and emails it when email is
   configured). It is valid for 7 days and works once.
3. The person opens the link, signs in or creates an account, and accepts. Acceptance needs **both** the secret **and** a
   signed-in account whose **confirmed** email is the invited address, so a forwarded or leaked link on its own grants nothing.
4. Accepting creates their portal account (using the name they enter) and their membership.

Staff can withdraw an open invitation, change a member's role, or remove their access at any time. Expired invitations do not
block sending a fresh one. A deactivated account cannot rejoin by invitation.

## Approvals

A milestone can be marked "needs approval". Staff move it to **awaiting approval**; a client **approver** of that organization
approves it, with an optional comment. Rules:

- Staff **cannot** mark a milestone approved. Only the approval action can.
- The check (this person is an approver of the milestone's own organization, it asks for approval, it is waiting) and the change
  happen in **one statement**, so two people approving at the same moment record exactly one approval (the other gets 409).
- An approved milestone is **locked**: staff cannot change or delete it. It is a record. Who approved and when is stored on it and
  in the audit log (against the client, not a staff member).

## Audit

Every portal change writes its audit entry **in the same transaction** as the change, so a change cannot happen without its
record. Staff changes are attributed to `actor_id`; client actions (accepting an invitation, approving) to the new
`client_actor_id`. Entries hold ids, roles, statuses and counts only: never names, email addresses, comments or update text.

## Database

Migrations `0012_project_manager_role` and `0013_client_portal`. Tables: `client_accounts`, `organizations`,
`organization_members`, `client_invitations`, `client_projects`, `project_milestones`, `project_updates` (and a `client_actor_id`
column on `audit_logs`). Organizations with projects are archived, never deleted (`on delete restrict`), so project history
cannot vanish by accident.

Row level security: staff (`owner`, `admin`, `project_manager`) can do everything; clients can **read** their own organization's
rows (and only published updates), never write, and never read invitations. As with leads, **no client database role has any table
grant**: the website reaches this data only through the API, and the policies are defence in depth. `database/tests/rls_check.sql`
proves them with a temporary grant: 12 kinds of people against all 7 tables (signed out; members and approvers of different
organizations; a removed member; a member of an archived organization; a deactivated account; a signed-in person with no
organization; sales; editor; admin; project manager), plus direct-write attempts.

## Local development

`API_ENV=development` with `ADMIN_DEV_LOGIN=true` also enables `POST /api/v1/dev/portal-login {"email": "..."}`, a stand-in for a
client signing in through Supabase. It issues a token for any existing, not-deactivated account and **grants nothing by itself**:
what the token can reach is still decided by membership. It never exists in production (the API refuses to start with dev login on
outside development). The end-to-end seed (`e2e/scripts/seed.sql`) creates a project manager, two client organizations, five
client logins and a project with milestones and updates for each organization.

Invitation emails link to `PUBLIC_SITE_URL` (or, if unset, the first `API_ALLOWED_ORIGINS` entry). Without email configured the
staff member still receives the link in the API response when creating the invitation.

## What is not built yet (and so not claimed)

- The client sign-in page, client project pages and the staff screens (round 3b). Until then the portal is used through the API.
- Documents and private file storage with short-lived signed links, project discussions, change requests, and invoices.
- The Technology Academy.
- Client sign-in and sign-up go through Supabase Auth, which has **not** been exercised against a real Supabase project from here.
  Switch **email confirmation ON** in Supabase: accepting an invitation requires a confirmed email, so an unconfirmed account can never join.
  The website's development stand-in (email-only sign-in) works only when running `next dev`, never in a production build, so the browser
  tests stand in for the sign-in step with a session and cover every other step for real.
- No retention job yet for old, accepted or expired invitations (they keep the invited email address). Decide a period with your
  lawyer; a periodic delete of invitations older than that is a one-line job.
