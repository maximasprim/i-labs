-- Set once a paid registration has been turned into an enrolment, so unenrolling someone stays final.
alter table course_registrations add column enrolled_at timestamptz;
