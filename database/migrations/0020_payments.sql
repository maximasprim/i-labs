alter table courses add column price_kes int not null default 0 check (price_kes between 0 and 10000000);
create table payments (
  id uuid primary key default gen_random_uuid(),
  registration_id uuid references course_registrations(id) on delete set null, -- the money trail outlives an erased registration
  provider text not null check (provider in ('mpesa','stripe')),
  amount_kes int not null check (amount_kes > 0),
  status text not null default 'pending' check (status in ('pending','paid','failed')),
  provider_ref text unique, receipt text not null default '',
  created_at timestamptz not null default now(), paid_at timestamptz
);
create index payments_registration_idx on payments (registration_id);
alter table payments enable row level security;
