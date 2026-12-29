alter table payments drop constraint payments_status_check;
alter table payments add constraint payments_status_check check (status in ('pending','paid','failed','refunded'));
alter table payments add column refund_ref text not null default '', add column refunded_at timestamptz;
