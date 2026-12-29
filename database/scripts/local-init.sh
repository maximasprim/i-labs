#!/usr/bin/env bash
# LOCAL ONLY: Supabase stand-in (first run), pending migrations, and one owner account.
set -euo pipefail
cd "$(dirname "$0")/.."
q() { psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 "$@"; }
[ -n "$(q -tA -c "select to_regclass('auth.users')")" ] || q -f tests/supabase_stub.sql
bash scripts/migrate.sh
q -c "insert into auth.users (email) select 'owner@local.test' where not exists (select 1 from auth.users where email='owner@local.test')" \
  -c "insert into profiles (id, full_name, role, is_active) select id, 'Local owner', 'owner', true from auth.users where email='owner@local.test' on conflict (id) do nothing"
