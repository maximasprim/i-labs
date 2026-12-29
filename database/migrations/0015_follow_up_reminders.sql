-- The follow-up date a reminder was last sent for. Moving the date makes the lead due for a new reminder.
alter table project_inquiries add column follow_up_reminded_for timestamptz;
