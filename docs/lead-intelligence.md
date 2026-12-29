# Lead intelligence

Helps the sales team see the most promising leads first, understand why, and prepare replies. AI assists; people decide.

## Priority scoring

Every new lead gets a score from 0 to 100 and a band (High, Medium, Low) the moment it arrives. The score is calculated by plain rules, not by an AI model, so the same lead always scores the same.

| Signal | Default points |
|---|---|
| Asked for a consultation | 20 |
| Budget preference (by range chosen) | up to 20 |
| Timeline preference (by choice) | up to 15 |
| Completed the project builder | 15 |
| Detailed description (300+ characters) | 10 |
| Chose a service or project type | 5 |
| Named an organization (yes or no, never which) | 5 |
| Prefers a call or WhatsApp | 5 |

High starts at 60 and Medium at 35. Owners and admins change every number on **Admin > Scoring**. Saving rescored every lead in one step and is audit-logged. Settings that would make High impossible, or put Medium above High, are refused.

**What is never used:** name, email address or its domain, country, the organization's name, or anything else about who the person is. A test fails if a personal attribute is ever added to the scoring inputs.

Each lead page lists every factor with its points and a plain-language reason, so nobody has to trust a mystery number. A builder brief also gets a project size estimate (small, medium or large), using the same thresholds as the Project Builder.

**Overrides:** any sales, admin or owner can set a different priority with a required reason (3 to 500 characters). The page then shows who changed it, when and why, and also the calculated priority. Overrides can be removed. Every change is audit-logged (the reason stays on the lead, not in the audit log), and the database refuses an override without a reason.

The budget ranges and timelines visitors choose from are managed by owners and admins under **Settings** in the admin area (one choice per line, up to 20 each, in the order to show them). Until staff save their own, and whenever the API cannot be reached, the defaults in `packages/shared/lead-options.json` are used; the website, the Go API and the AI service each hold a copy of those defaults and a test in each fails if they drift. These choices are guidance for the team, never a quote.

**Changing them keeps scoring honest.** Saving the lists also updates the scoring points in the same transaction: a choice you keep keeps its points, a new choice starts at 0 (the screen lists them so you can set points under Lead scoring), choices you remove are dropped, and every existing lead is rescored. A lead that chose a removed option now scores 0 for that factor, but what the visitor actually chose is never rewritten and still shows on the lead. A change is refused, and nothing is saved, if it would make High priority unreachable. The assistant is told the current choices each time it prepares a brief, so it only picks from what the forms offer.

## AI draft for staff

On a lead page, **Prepare summary and draft follow-up** asks the AI service for:

- a neutral summary of the project request,
- up to three services that may fit (only real services, each with a reason),
- up to four things worth asking,
- a short follow-up email draft with `[Name]` and `[Your name]` placeholders.

It only happens when staff click the button. Nothing is sent to the lead automatically.

**What leaves our systems:** only the project request (message or the builder answers, budget and timeline choices, service or project type, whether a consultation was requested). The name, email address, organization and country are never sent. Email addresses, links and phone numbers (9 or more digits) typed into the message are removed first. People can still type other identifying details into a free-text message, so the message text should be treated as going to the AI provider chosen in `docs/ai.md`.

**Safety checks on what comes back:** services must exist, links are removed everywhere, and a follow-up containing prices, percentages, certifications, client claims or delivery times is replaced by a plain template. The prompt forbids inferring anything about the person. If the AI is unavailable, a simple template draft is returned and labelled as such. Every draft request is audit-logged, without its content.

## Reports (Admin > Reports)

For leads received in a chosen period (default 90 days, up to 366):

- **Funnel:** leads that ever reached New, Contacted, Qualified, Proposal and Won, with conversion from the previous stage and from all new leads. It uses the recorded status history, so a lead won straight from New still counts at every earlier stage. Spam is excluded. Leads moved before history was kept have approximate history.
- **Response time:** average and median time to first response, share answered within 24 hours, and leads still waiting after 24 hours.
- **Demand:** which services and project types people ask for.
- **Sources:** website form, project builder, assistant brief.
- **Priority** distribution (including how many were set by staff) and **leads per week**.

## Not built yet

- Follow-up reminders by email or notification (the dashboard already shows overdue follow-ups).
- Consultation scheduling.
- Scoring from outcomes (learning which signals actually predict wins). With little data this would be unreliable, so scoring stays rule-based and adjustable.
