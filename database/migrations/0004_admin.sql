-- 0004_admin.sql: indexes and constraints for the admin dashboard
begin;
-- One author record per staff profile (used when an editor writes an article)
create unique index authors_profile_unique on authors (profile_id) where profile_id is not null;
-- Follow-up reminders
create index inquiries_follow_up on project_inquiries (follow_up_at) where follow_up_at is not null;
-- Audit lookups by entity
create index audit_entity on audit_logs (entity, entity_id, created_at desc);
commit;
