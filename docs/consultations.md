# Consultation booking

Visitors pick a time to talk to the team. Every request holds its slot, becomes a lead, and waits for staff to confirm.

## For visitors

The page is at `/book-a-consultation`. A "Book a consultation" link appears on the home page, in the footer and in the chat assistant, but only while booking is open.

- The visitor chooses their own time zone (their browser's zone is selected for them) and sees days and times in it.
- They give their name, email, an optional note about what to discuss, and agree to the privacy notice.
- On success they get a reference number and a confirmation email that states the time in both their zone and ours. The time is **held**, not yet confirmed.
- If someone else just took the time, they are told and shown the remaining times.
- If there are no free times they are pointed to the project form.

## For staff

- **Admin > Availability** (owners and admins): switch booking on or off, set the business time zone, weekly hours (like `09:00-12:30, 14:00-17:00`, empty for a day off), consultation length (15 to 120 minutes), minimum notice, how far ahead people can book (up to 90 days), the daily limit, and days off.
- **Admin > Consultations** (owners, admins, sales): see upcoming, waiting, confirmed, completed and cancelled consultations, each with the time in the business zone and in the visitor's own.
  - **Confirm** (with an optional https meeting link) emails the visitor the confirmation and link.
  - **Cancel** emails the visitor that it could not go ahead and frees the time. An optional internal note is never sent to the visitor.
  - **Mark completed** closes a confirmed consultation.
  - Allowed moves: waiting to confirmed or cancelled, confirmed to completed or cancelled. Nothing else.
- Every consultation also appears as a lead (source "Consultation booking"), scored with the consultation-request points, so it flows through the normal lead process. Changes are audit-logged.
- Your team also gets an email for each new request when `INQUIRY_NOTIFY_TO` is set.

## Defaults and safety

- Booking is **off** until an owner or admin turns it on. If saved settings are ever invalid it stays closed.
- The default business time zone is Africa/Nairobi, with Monday to Friday 09:00 to 17:00 in 30-minute slots. Change it to match your team. The settings screen shows the zone prominently.
- **No double booking:** bookings are serialised with a database lock and a unique index on the start time. A test fires 20 simultaneous bookings at one slot and checks that exactly one wins and no leads are left behind for the losers.
- **Daylight saving:** slots are built from real local times in the business zone, so 09:00 stays 09:00 when the clocks change. Tests cover the 2026 clock changes in four zones, check there are never overlapping or duplicate slots, and that a visitor far from the business sees the right day.
- A slot must be exactly one the calendar offers: on the slot boundary, inside the hours, not on a day off, past the notice period, within the horizon, under the daily limit, and not overlapping another booking.
- Booking uses the same spam protections as the other forms: a honeypot field and a per-visitor rate limit.

## Not built yet

- Rescheduling (cancel and book again for now).
- Calendar invitations (.ics files) or syncing with Google or Outlook calendars. Integrating a scheduling provider needs your credentials.
- Reminder emails before a consultation.
- Generating video meeting links automatically (staff paste a link when confirming).
