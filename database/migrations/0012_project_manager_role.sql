-- Phase 3: a project manager runs client projects (organizations, milestones, updates) but sees no leads and edits no website content.
-- A new enum value cannot be used in the transaction that adds it, so this is its own migration; 0013 uses it.
alter type admin_role add value if not exists 'project_manager';
