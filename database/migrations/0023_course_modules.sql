-- Lessons can be grouped under a module heading.
alter table course_lessons add column module text not null default '';
