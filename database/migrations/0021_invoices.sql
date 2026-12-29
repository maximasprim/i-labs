-- Project invoices in shillings, without tax. Payments may now settle an invoice instead of a registration.
create sequence project_invoice_seq;
create table project_invoices (
  id uuid primary key default gen_random_uuid(),
  number text not null unique default 'INV-' || to_char(now(), 'YYYY') || '-' || lpad(nextval('project_invoice_seq')::text, 4, '0'),
  project_id uuid not null references client_projects(id) on delete restrict,
  description text not null, amount_kes int not null check (amount_kes between 1 and 10000000),
  due_on date not null,
  status text not null default 'open' check (status in ('open','paid','void')),
  created_at timestamptz not null default now(), paid_at timestamptz
);
create index project_invoices_project_idx on project_invoices (project_id, created_at);
alter table project_invoices enable row level security;
alter table payments add column invoice_id uuid references project_invoices(id) on delete restrict;
