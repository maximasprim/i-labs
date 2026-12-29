# API reference

The Go API is described in `docs/openapi.yaml` (OpenAPI 3.1): 118 operations, 165 reusable schemas. Open it in any OpenAPI viewer or editor to browse it, try requests, or generate a client. Everything is under `/api/v1`.

Read `docs/deployment.md` first for how the pieces fit: the browser talks only to the website, the website's own `/api` routes pass requests to this API, and the API talks to the database, the email service and the AI service.

## The conventions in one minute

- **Envelope.** Success is `{"data": ..., "meta": ...}`. Failure is `{"error": {"code", "message", "fields"}}`, where `fields` maps a field name to a message a person can read. Lists carry `meta: {page, pageSize, total}` (12 per page on public lists, 20 on admin lists, at most 50).
- **Every response has an `X-Request-ID`**, which also appears in the server log. Quote it when reporting a problem.
- **Rate limits.** Endpoints that take submissions allow a limited number of requests a minute per visitor address. Over the limit: `429`, `Retry-After: 60`, code `rate_limited`.
- **Public content is published content only.** Drafts, archived items and items scheduled for later are never returned, even by direct address. This covers articles, projects, products, services, industries, questions and the technology catalogue.
- **The assistant only recommends what exists.** A service that staff archive or rename is removed from the assistant's suggestions, so visitors are never sent to a missing page.
- **Admin.** Send a Supabase access token as `Authorization: Bearer <token>`. `401` means no valid sign-in. `403` means a valid sign-in that is not allowed: no active staff profile, a deactivated account, or a role that does not permit the action. The API reads the role from the `profiles` table on every request and ignores any role inside the token.
- **Company details.** `GET /site/company` returns the contact details staff entered under Settings (email, phone, address, social links; each optional). Every value is re-checked before it is sent, and notification recipients are never part of it. The website falls back to its deployment settings for empty fields.
- **Budget ranges and timelines.** `GET /site/lead-options` returns the choices the forms offer (staff-managed, or the built-in defaults), always with at least one of each, so the forms never lose their drop-downs.
- **Visitor-written text** (lead descriptions, project briefs, saved chats) comes back exactly as written. Show it as plain text.
- **Not in the spec:** `POST /dev/login`, a development-only sign-in that does not exist in production.

## Who can do what (admin)

Generated from the `x-roles` of each operation in the spec. The contract test (below) checks every cell of this table against the running API, for a signed-out caller, each role, a deactivated account, and a signed-in person with no staff profile.

| Operation | What it does | owner | admin | sales | editor | project manager |
|---|---|---|---|---|---|---|
| `GET /admin/dashboard` | Headline numbers for the dashboard | yes | yes | yes | yes | yes |
| `GET /admin/leads` | Search and filter leads | yes | yes | yes | no | no |
| `GET /admin/leads/export.csv` | Download leads as a spreadsheet file | yes | yes | no | no | no |
| `GET /admin/leads/{id}` | One lead with its notes, activity, brief and score | yes | yes | yes | no | no |
| `PATCH /admin/leads/{id}` | Change status, assignment or follow-up date | yes | yes | yes | no | no |
| `POST /admin/leads/{id}/insights` | An AI summary and a draft follow-up message | yes | yes | yes | no | no |
| `POST /admin/leads/{id}/notes` | Add an internal note | yes | yes | yes | no | no |
| `PUT /admin/leads/{id}/priority` | Override the computed priority, or remove the override | yes | yes | yes | no | no |
| `GET /admin/reports` | Funnel, response time and demand reports | yes | yes | yes | no | no |
| `GET /admin/scoring` | The priority score settings | yes | yes | no | no | no |
| `PUT /admin/scoring` | Change the priority score settings | yes | yes | no | no | no |
| `GET /admin/settings/company` | The company contact details staff entered | yes | yes | no | no | no |
| `PUT /admin/settings/company` | Change them (every field optional; links must be https on the right network) | yes | yes | no | no | no |
| `GET /admin/settings/lead-options` | The budget ranges and timelines visitors choose from | yes | yes | no | no | no |
| `PUT /admin/settings/lead-options` | Change them; also reconciles lead scoring points and rescores every lead, in one transaction | yes | yes | no | no | no |
| `GET /admin/settings/notifications` | Who receives internal notifications, and which source is in use | yes | yes | no | no | no |
| `PUT /admin/settings/notifications` | Change the recipient list (up to 5; empty means the deployment setting) | yes | yes | no | no | no |
| `GET /admin/staff` | Staff who can be assigned a lead | yes | yes | yes | no | no |
| `GET /admin/articles` | All articles, including drafts | yes | yes | no | yes | no |
| `POST /admin/articles` | Write an article | yes | yes | no | yes | no |
| `GET /admin/articles/{id}` | One article for editing | yes | yes | no | yes | no |
| `PUT /admin/articles/{id}` | Change an article | yes | yes | no | yes | no |
| `GET /admin/faqs` | All questions, including drafts | yes | yes | no | yes | no |
| `POST /admin/faqs` | Add a question | yes | yes | no | yes | no |
| `GET /admin/faqs/{id}` | One a question for editing | yes | yes | no | yes | no |
| `PUT /admin/faqs/{id}` | Change a question | yes | yes | no | yes | no |
| `GET /admin/industries` | All industries, including drafts | yes | yes | no | yes | no |
| `POST /admin/industries` | Add an industry | yes | yes | no | yes | no |
| `GET /admin/industries/{id}` | One an industry for editing | yes | yes | no | yes | no |
| `PUT /admin/industries/{id}` | Change an industry | yes | yes | no | yes | no |
| `GET /admin/products` | All products, including drafts | yes | yes | no | yes | no |
| `POST /admin/products` | Add a product | yes | yes | no | yes | no |
| `GET /admin/products/{id}` | One product for editing | yes | yes | no | yes | no |
| `PUT /admin/products/{id}` | Change a product | yes | yes | no | yes | no |
| `GET /admin/projects` | All case studies, including drafts | yes | yes | no | yes | no |
| `POST /admin/projects` | Add a case study | yes | yes | no | yes | no |
| `GET /admin/projects/{id}` | One case study for editing | yes | yes | no | yes | no |
| `PUT /admin/projects/{id}` | Change a case study | yes | yes | no | yes | no |
| `GET /admin/services` | All services, including drafts | yes | yes | no | yes | no |
| `POST /admin/services` | Add a service | yes | yes | no | yes | no |
| `GET /admin/services/{id}` | One a service for editing | yes | yes | no | yes | no |
| `PUT /admin/services/{id}` | Change a service | yes | yes | no | yes | no |
| `GET /admin/technologies` | The whole technology catalogue, including drafts | yes | yes | no | yes | no |
| `POST /admin/technologies` | Add a technology | yes | yes | no | yes | no |
| `GET /admin/technologies/{id}` | One a technology for editing | yes | yes | no | yes | no |
| `PUT /admin/technologies/{id}` | Change a technology | yes | yes | no | yes | no |
| `GET /admin/assistant` | Which AI providers are configured and in use | yes | yes | no | no | no |
| `POST /admin/assistant/provider` | Choose which AI provider answers first | yes | yes | no | no | no |
| `GET /admin/conversations` | Saved assistant conversations | yes | yes | yes | no | no |
| `GET /admin/conversations/summary` | Whether chats are being saved, and how many are kept | yes | yes | yes | no | no |
| `GET /admin/conversations/{id}` | Read one saved conversation | yes | yes | yes | no | no |
| `POST /admin/conversations/{id}/erase` | Permanently delete one saved conversation | yes | yes | no | no | no |
| `GET /admin/consultations` | Consultation requests | yes | yes | yes | no | no |
| `GET /admin/consultations/availability` | When consultations can be booked | yes | yes | no | no | no |
| `PUT /admin/consultations/availability` | Change when consultations can be booked | yes | yes | no | no | no |
| `PATCH /admin/consultations/{id}` | Confirm, cancel or complete a consultation | yes | yes | yes | no | no |
| `GET /admin/me` | Who am I | yes | yes | yes | yes | yes |
| `GET /admin/team` | Everyone with staff access | yes | yes | no | no | no |
| `POST /admin/team` | Give someone staff access | yes | yes | no | no | no |
| `PATCH /admin/team/{id}` | Change someone's role, name or whether they are active | yes | yes | no | no | no |
| `GET /admin/portal/organizations` | Client organizations | yes | yes | no | no | yes |
| `POST /admin/portal/organizations` | Add a client organization | yes | yes | no | no | yes |
| `GET /admin/portal/organizations/{id}` | An organization with its members and open invitations | yes | yes | no | no | yes |
| `PATCH /admin/portal/organizations/{id}` | Rename or archive an organization | yes | yes | no | no | yes |
| `POST /admin/portal/organizations/{id}/invitations` | Invite someone to an organization | yes | yes | no | no | yes |
| `DELETE /admin/portal/invitations/{id}` | Withdraw an open invitation | yes | yes | no | no | yes |
| `PATCH /admin/portal/members/{id}` | Change a member's role or remove their access | yes | yes | no | no | yes |
| `GET /admin/portal/managers` | Who can be put in charge of a client project | yes | yes | no | no | yes |
| `GET /admin/portal/projects` | Client projects | yes | yes | no | no | yes |
| `POST /admin/portal/projects` | Create a client project | yes | yes | no | no | yes |
| `GET /admin/portal/projects/{id}` | A project as staff see it, including draft updates | yes | yes | no | no | yes |
| `PATCH /admin/portal/projects/{id}` | Change a client project | yes | yes | no | no | yes |
| `POST /admin/portal/projects/{id}/milestones` | Add a milestone | yes | yes | no | no | yes |
| `PATCH /admin/portal/milestones/{id}` | Change a milestone | yes | yes | no | no | yes |
| `DELETE /admin/portal/milestones/{id}` | Delete a milestone | yes | yes | no | no | yes |
| `POST /admin/portal/projects/{id}/updates` | Write a progress update | yes | yes | no | no | yes |
| `PATCH /admin/portal/updates/{id}` | Edit, publish or take back a progress update | yes | yes | no | no | yes |

## Client portal (signed-in clients)

Client operations use a client token, not a staff token. Every request checks that the person is an active member of an active client organization, and everything they can reach is limited to that organization. Something that belongs to another organization is answered exactly like something that does not exist (404), so ids cannot be probed. Staff tokens are not client tokens, and the reverse.

| Operation | What it does | Who |
|---|---|---|
| `POST /portal/invitations/preview` | Which organization an invitation is from (before signing in) | anyone holding the invitation secret; rate limited |
| `GET /portal/me` | The signed-in client and their organizations | an active client member |
| `GET /portal/projects` | Your projects | an active client member |
| `GET /portal/projects/{id}` | One of your projects | an active client member |
| `POST /portal/milestones/{id}/approve` | Approve a milestone that is waiting for approval | an active client member, approvers only |
| `POST /portal/invitations/accept` | Accept an invitation | any signed-in account whose confirmed email was invited |

Some operations have finer rules than the table shows. Owners, admins and editors manage services, industries, questions and the technology catalogue; admins can add and change editors and sales staff but not owners; nobody can change their own access; the last owner can never be removed; sales staff can assign a lead only to themselves. The dashboard returns less to some roles: editors get only publication counts, and only owner and admin get recent activity.

## Keeping the spec honest

A description of an API that has drifted from the real thing is worse than none, so a test compares them on every change:

```
e2e/scripts/run-contract.sh
```

It starts the database, the API and the AI service (no website needed), then:

1. checks that `docs/openapi.yaml` is valid OpenAPI 3.1;
2. asks the API for the routes it really serves (`api -routes`) and requires them to match the spec exactly, both ways;
3. calls every operation with real data, checking every response status and body against the spec. Response objects are closed, so a field added to the code and not to the spec fails;
4. checks every admin operation as every kind of caller (about 430 checks) against its `x-roles`;
5. checks that the rate limit answers `429` with `Retry-After`, in the documented shape.

To prove the test notices, it was run against ten deliberately wrong copies of the spec (a missing route, an extra route, a wrong role, a wrong type, a missing field, an undocumented status, a field the API lacks, a too-narrow enum, an admin operation with no security): all ten failed for the right reason.

### Adding or changing an endpoint

1. Add the route in `services/api/cmd/api/main.go` (or the admin package) as usual.
2. Add the operation to `docs/openapi.yaml`: its summary, its `x-roles` if it is an admin operation, every status it can return, and the schemas of its request and response.
3. Add a call for it to `services/api/contract/check_contract.py`, covering the success case and the main failure cases.
4. Run `e2e/scripts/run-contract.sh`. It names the first mismatch. Mind YAML: write text containing a comma, colon or bracket inside a single-line `{ ... }` in quotes, or the text is silently cut short at the comma.

### What the contract test does not cover

Server errors (`5xx`) and the `X-Request-ID` value; sending real email; real answers from a language model (the contract run uses built-in answers, because it has no real provider key); and the development login. Rate limits are checked on one endpoint, not all of them.

## Sending an inquiry with files

Attachments are a two-step flow, because files are checked and stored before the inquiry exists.

1. `GET /uploads/config` says whether attachments are on (`enabled`) and the limits (`maxBytes`, `maxFiles`, `accept`, `pendingHours`). When `enabled` is false there is nothing else to do.
2. `POST /uploads` once per file, as `multipart/form-data` with exactly one part named `file`. The reply is `201` with an `id`. Only PDF, PNG, JPEG, plain text, Word (.docx) and Excel (.xlsx) are accepted, judged by the file's content and not its name or declared type. Failures are `413` (too large), `422` (not an accepted file, with a plain-words message), `429` (too fast), `503` (`uploads_disabled`, or `uploads_busy` when too many files are waiting).
3. `POST /inquiries` with `attachmentIds` set to the ids. They are attached together with the inquiry or not at all: if any file expired (`pendingHours`), was already used, or does not exist, the whole request is refused with `422` and a field error on `attachmentIds`, and nothing is saved. Redo the uploads and send again.

A file that is never sent with an inquiry is deleted after `pendingHours`. The ids are random and cannot be guessed, and each is single use: a file belongs to the first inquiry that claims it. Staff read files with `GET /admin/uploads/{id}/download` (owner, admin, sales; audited) and owners and admins erase them with `POST /admin/uploads/{id}/erase`.

## Pictures

Staff add pictures to a library and use them in articles, portfolio and product images, logos and author photos.

- `POST /admin/media` as `multipart/form-data` with `alt` (3 to 200 characters, required) and one `file` (PNG or JPEG, judged by content). Hidden data in the picture, such as where a photo was taken, is removed before it is stored. The reply gives the picture's `url`, for example `/media/0f8e1a2b-...`.
- Use that `url` wherever an image is wanted: in a project's or product's `images` list (`{ "url": "/media/...", "alt": "..." }`), as a product `logoUrl`, or in article Markdown as `![description](/media/...)`. Full `https://` links keep working; any other kind of address is refused.
- `GET /media/{id}` is public and needs no sign-in. A picture never changes, so it is sent with a one-year cache and an `ETag`; send `If-None-Match` to get `304`. Only library pictures can be fetched this way.
- `PATCH /admin/media/{id}` changes the description. To replace a picture, add a new one.
- `POST /admin/media/{id}/erase` deletes a picture, or answers `409 media_in_use` naming the article, project, product or author that still shows it. Nothing is deleted in that case.
- `GET /admin/media?q=&page=&pageSize=` lists pictures newest first. `q` searches names and descriptions; `%` and `_` are matched literally.

Owner, admin and editor may do all of these; sales and clients may not. When file storage is not configured, the admin operations answer `503 storage_unavailable` and `GET /media/{id}` answers `404`.
