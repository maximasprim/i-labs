# AI Technology Consultant

The assistant lives in `services/ai` (FastAPI). It answers visitors from approved company content, helps them find the right service and gathers project details. It never decides prices, timelines, credentials or client claims.

## Choosing the LLM provider

Three providers are supported through small adapters that talk to each vendor's HTTP API directly (no vendor SDKs). **Gemini is the default.**

| Setting | Meaning |
|---|---|
| `LLM_PROVIDER` | `gemini` (default), `openai` or `anthropic` |
| `LLM_FALLBACK_PROVIDERS` | Backups tried in order if the active one fails, for example `openai,anthropic` |
| `GEMINI_API_KEY`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY` | A provider with no key is never called and cannot be selected |
| `GEMINI_MODEL`, `OPENAI_MODEL`, `ANTHROPIC_MODEL` | Override the default model name |

Change the provider by editing `LLM_PROVIDER` and restarting, or switch live (until the next restart) with `POST /v1/admin/provider {"provider":"openai"}` and the internal token. `GET /v1/status` shows each provider's state. Owners and admins can also switch it from Admin > Assistant (see below).

With no keys at all the assistant still works: it answers from approved content using simple keyword matching and says so (`mode: "fallback"`).

### What each adapter calls (checked against the vendors' documentation, October 2026)

| Provider | Endpoint | Default model | Notes |
|---|---|---|---|
| Gemini | `POST /v1beta/models/{model}:generateContent`, key in the `x-goog-api-key` header | `gemini-3.6-flash` | Google recommends pinning a stable model name for production. The `-latest` aliases are swapped silently, so they are not used. Google describes its newer Interactions API as the main surface for new models; `generateContent` is still documented and supported, and the adapter is isolated so it can be swapped later. |
| OpenAI | Responses API, `POST /v1/responses`, `store: false` | `gpt-5.6` | `gpt-5.6` is a documented alias for the largest tier. For lower cost pick a smaller model with `OPENAI_MODEL` after checking OpenAI's model and pricing pages. Reasoning models may reject a temperature, so it is only sent if you set `AI_TEMPERATURE`. Reasoning tokens count against the output limit, so keep `AI_MAX_OUTPUT_TOKENS` generous. |
| Anthropic | Messages API, `POST /v1/messages`, headers `x-api-key` and `anthropic-version: 2023-06-01` | `claude-haiku-5-5` | The endpoint, headers and error format were confirmed with real unauthenticated requests. |

Vendors retire models. A retired model name returns an error, which the router treats as a configuration problem: it stops using that provider for five minutes, logs why, and moves to the next one.

## How a reply is produced

1. The visitor message is cleaned and length-checked.
2. **Questions only the team can answer** (prices, quotes, certifications, awards, clients, case studies) are answered in code with a human handover. They never reach a model.
3. The daily request cap and per-session turn cap are checked.
4. The system prompt is built from the website's own service and industry data. Visitor text is only ever sent as a user message, never placed in the system prompt.
5. The router tries the active provider, then the fallbacks. A provider that keeps failing is skipped for a minute. A **safety refusal is final**: other providers are not asked, so a visitor cannot shop around for a more permissive model.
6. The reply is checked in code. Anything containing prices, percentages, certifications, awards, client claims or delivery times is replaced with the human handover. Links the model invented are removed; only real site pages may appear.
7. Recommended services come from keyword matching in code, not from the model, so links cannot be hallucinated.
8. Every response carries the AI disclosure.

If every provider fails, the deterministic answer is returned instead, so the chat never shows an error page.

## Keeping the knowledge in sync

`app/knowledge_data.json` is generated from `apps/web/src/data/services.ts`, `industries.ts`, `builder.ts` and `config/site.ts` (the default budget ranges and timelines; the Go API sends the current, staff-managed ones with each brief request, and the service falls back to these defaults when none are sent or they are unusable):

```bash
cd services/ai && python scripts/sync_knowledge.py
```

A test fails if the website data and the generated file drift apart.

## Privacy and cost

- Visitor messages are sent to whichever vendor is active. Name the AI assistant and its providers in the Privacy Policy before launch (the widget is not on the site yet).
- Sessions are kept in memory only and expire after `AI_SESSION_TTL_MINUTES` of inactivity. Nothing is written to disk. Database storage with retention comes with the admin review features.
- Logs record provider, model and token counts, never message text or keys.
- `AI_DAILY_REQUEST_LIMIT` caps model calls per UTC day so a bug or abuse cannot run up a bill. Per-visitor rate limits belong at the Go API when the chat is connected.
- The service is internal. In production it refuses to start without `AI_INTERNAL_TOKEN`, and every `/v1` endpoint requires it.

## Connecting to the website

```
Browser -> Next.js /api/assistant/chat -> Go API /api/v1/assistant/chat -> AI service /v1/chat -> LLM provider
```

- The browser never sees the API or AI service addresses. The Go API validates the message (1 to 1000 characters), adds the internal token, and returns only a fixed set of fields, so the provider, model and any upstream error text cannot reach visitors.
- If the AI service is down, visitors see a short message pointing to the project form, never an error page.
- Set `AI_SERVICE_URL` (and the same `AI_INTERNAL_TOKEN` on both services) on the Go API to switch the assistant on. Without it the chat button does not appear. The button asks `/api/assistant/status` when a page loads (cached for 30 seconds), so switching the assistant on or off takes effect within seconds and the public pages stay fully static.
- The chat code is downloaded only when a visitor first opens the chat.
- **Hand-off to the project form:** after two messages, or when the assistant hands over to the team, the visitor is offered "Continue to the project form". Clicking it copies only the visitor's own words (never the assistant's text) into the form's description box, labelled and editable. Nothing is submitted until the visitor sends the form.
- **From chat to project brief:** after two messages the visitor can choose "Create a project brief from this chat". The AI service prepares a brief from the visitor's own messages only (the assistant's replies are excluded, so it cannot put claims into a brief). Every value the model returns is checked in code against the real Project Builder options: the project type, features, platforms, integrations, timeline and budget range must match the lists exactly, features must belong to the chosen type, and links are removed. If the model fails or returns something unusable, the brief falls back to the visitor's own words as the objectives. The visitor is then taken to the Project Builder with the fields filled in and a notice that the brief is AI-prepared and preliminary. They review every step, add their contact details and consent, and submit it themselves through the normal builder path, so there is no separate way for chat content to enter the lead system. Briefs that began in the chat are marked `assistant_brief` on the lead (shown as "Assistant brief" in the dashboard); the marker is reported by the visitor's browser, so treat it as a reporting label, not proof.
- **Per-visitor limits:** chat is limited to `CHAT_RATE_LIMIT_PER_MIN` messages a minute per visitor. Because visitors reach the API through the web server, set `API_TRUSTED_PROXY_HOPS` to the number of proxies in front of the API that append the visitor's address to `X-Forwarded-For` (for example 1 behind Vercel). The address is read from the right of that header so a visitor cannot choose their own identity. Left at 0, every visitor shares one limit.
- **Switching providers from the dashboard:** owners and admins can open Admin > Assistant to see each provider's state and daily usage and to make a different provider active. The change is immediate, lasts until the AI service restarts, is audit-logged, and clears any temporary pause on the chosen provider. Providers without an API key cannot be selected.

## Reading from published articles

When a visitor asks a question, the Go API looks for published Insights articles about it and hands the AI service up to three short pointers (title, link, a short excerpt). The AI service never touches the database.

- Search is Postgres full-text search over article title, excerpt and body (migration `0007_article_search.sql`). It uses the same visibility rule as the public Insights pages, so drafts, archived and not-yet-due scheduled articles are never found, even if a visitor types their exact title. Visitor words become plain search terms: quotes, operators and SQL have no effect.
- The excerpts are treated as data. They are cleaned to one flat line each, length-limited, placed after the rules in a labelled block that says they are never instructions, and the model is told not to repeat figures, prices, timelines or client claims from them. The reply is still checked by the same policy filter, so an article cannot be used to smuggle in a price or a promise.
- Links: the only article links a reply may keep are the ones handed over for that question. Any other link is removed.
- The matching articles also appear as suggestion links under the reply ("related reading"), but only on answers the assistant actually gave: never on escalated or limited answers.
- A slow or failing lookup (1.5 second limit) simply means no references. The chat never waits on it or fails because of it.
- Only articles are used. Case studies and products are deliberately left out for now: the assistant must not talk about client work or results, and questions about case studies are still answered by the team.
- Postgres full-text search was chosen over pgvector because Anthropic has no embeddings endpoint and the site should work with any of the three providers. Semantic search can be added later if the article library grows enough to need it.

## Saved conversations (optional, off by default)

Set `ASSISTANT_RETENTION_DAYS` to a number from 1 to 365 to save visitors' chats for staff review. Empty, 0 or anything that is not a clear number means nothing is saved, which is the default.

- **What is saved:** each visitor message and the assistant's answer, with the time, the answer type and whether it needed a human. Email addresses, web links and phone numbers are removed from both sides before anything is written. One conversation keeps at most 200 messages.
- **How long:** each conversation is deleted automatically that many days after its last message. A purge job runs when the API starts and then every hour. If you shorten the setting, conversations already saved are brought forward to the new, shorter limit at the next purge. Switching saving off does not wipe existing conversations, but they still disappear when their own time is up.
- **Who can see them:** database access is blocked for the public (row level security with no public policy). Staff reach them only through the admin API: owner, admin and sales can read, only owner and admin can erase one (for example when a visitor asks). Every time a conversation is opened or erased it is written to the audit log with the message count and never the text. A conversation that has expired is hidden at once, even before the purge removes it.
- **What visitors see:** when saving is on, the chat window says how many days chats are kept, and the Privacy Policy states it too (the page asks the API, so it never says "not stored" while saving is on; if the API cannot be reached it uses neutral wording).
- **Never breaks a chat:** saving has a 2 second limit. If the database is slow or down the visitor still gets their answer, and the failure is logged without any message text. Failed or unavailable AI answers are not saved.
- **Where:** admin page `/admin/conversations`; tables `assistant_conversations` and `assistant_messages` (migration `0008_assistant_conversations.sql`).
- **Before turning it on:** have the Privacy Policy wording reviewed for your situation (the text is a draft, and rules differ by country), and decide who on the team should have access.

## The assistant and the managed site content

The assistant answers from its own **approved knowledge** (`services/ai/app/knowledge_data.json`), which is deliberately separate from the services and industries staff manage in the admin area. Approved knowledge is what the company has confirmed the assistant may say, and it changes only on purpose. Editing a service on the website does not change what the assistant says about it. If you change what a service is or does in a way the assistant should know, update the approved knowledge too.

One link between the two is automatic: **the assistant never recommends a service that is not published right now.** If staff archive or rename a service, the API removes it from the suggestions before they reach the visitor, so nobody is sent to a missing page. If the list of published services cannot be read, or is empty, suggestions are passed on unchanged, because the API cannot tell. The reply text itself is not rewritten: a link the model writes inside a sentence is limited to the pages the approved knowledge knows, so after a rename it could still name an old address.

## Not built yet

- Semantic (embedding) search. Full-text search covers the current need.
- Letting a visitor delete their own chat from the chat window (today they ask the team, who erase it from the admin page).
