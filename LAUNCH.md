# Launch checklist

## 1. Try it locally
Run `bash start.sh` (Windows: `docker compose -f infra/docker-compose.local.yml up --build`).
Site http://localhost:3000, staff http://localhost:3000/admin/login as owner@local.test. Local use only.

## 2. Code
- [ ] Push to a private GitHub repository and get CI green (container builds and vulnerability scans have never run).

## 3. Accounts and settings (see .env.example and docs/deployment.md)
- [ ] Supabase: run all migrations (0001 to 0025), enable email confirmation, set up private storage.
- [ ] Enable TOTP multifactor in Supabase, set STAFF_MFA_REQUIRED=true for the website and API, and test a staff sign-in. A lost phone: remove the factor in the Supabase dashboard.
- [ ] Create the staff accounts. Michael Maxwell needs the owner role; set CERTIFICATE_APPROVER_EMAIL to his email.
- [ ] Resend: verify your sending domain.
- [ ] One AI provider key (optional; the assistant has built-in answers without it).
- [ ] M-Pesa Daraja and Stripe: test in both sandboxes before using live keys.

- [ ] Calendar (optional): set CALENDAR_FEED_TOKEN and add `<API address>/api/v1/calendar/<token>` in Google Calendar (Other calendars, From URL) or Outlook (Subscribe from web). Changes can take hours to appear.

## 4. Test on staging
- [ ] Send an inquiry and book a consultation; check the emails arrive.
- [ ] Create a client account, share a document, post a message, approve it.
- [ ] Register for a course, pay by M-Pesa and by card, enrol, complete a lesson, issue a certificate.
- [ ] Check the home page on an inexpensive phone (the hero animation has not been performance-tested).
- [ ] Run Lighthouse and check with a screen reader.

## 5. Content and legal
- [ ] Contact details, real case studies, services, courses and prices; open booking.
- [ ] Have a lawyer review Privacy and Terms. They must cover training registrations, payments, certificates and how long you keep them.
- [ ] Agree a refund policy. Refunds are done by hand in M-Pesa or Stripe.
- [ ] Set up backups and try a restore (docs/backup-recovery.md).

## Not built
Subscriptions, tax on invoices (none is added), M-Pesa automatic reversal, two-way calendar sync,
and recovery of a lost M-Pesa confirmation.
