#!/usr/bin/env bash
# Tests database/scripts/migrate.sh against a throwaway local Postgres. Needs a superuser connection:
#   PGPASSWORD=... database/tests/migrate_test.sh        (PGHOST, PGUSER default to localhost, postgres)
set -uo pipefail
HERE="$(cd "$(dirname "$0")/.." && pwd)"; MIG="$HERE/scripts/migrate.sh"
H="${PGHOST:-localhost}"; U="${PGUSER:-postgres}"; P="${PGPASSWORD:-pw}"
admin() { PGPASSWORD="$P" psql -h "$H" -U "$U" -X -q -tA -v ON_ERROR_STOP=1 "$@"; }
url() { echo "postgres://$U:$P@$H:5432/$1?sslmode=disable"; }
fail=0; ok() { echo "  ok   $1"; }; bad() { echo "  FAIL $1"; fail=1; }
fresh() { admin -d postgres -c "drop database if exists $1" -c "create database $1" >/dev/null; admin -d "$1" -f "$HERE/tests/supabase_stub.sql" >/dev/null; }
count() { admin -d "$1" -c "select count(*) from schema_migrations"; }
TOTAL=$(ls "$HERE"/migrations/*.sql | wc -l)

echo "migrate.sh"
fresh mig_a
out=$(DATABASE_URL=$(url mig_a) "$MIG" 2>&1) && [ "$(count mig_a)" = "$TOTAL" ] && ok "applies every migration on an empty database and records them" || { bad "first run"; echo "$out"; }
out=$(DATABASE_URL=$(url mig_a) "$MIG" 2>&1); echo "$out" | grep -q "up to date" && [ "$(count mig_a)" = "$TOTAL" ] && ok "running it again changes nothing" || bad "second run"
[ "$(admin -d mig_a -c "select relrowsecurity from pg_class where relname='schema_migrations'")" = "t" ] && ok "the record table has row level security on" || bad "RLS on schema_migrations"
DATABASE_URL=$(url mig_a) "$MIG" --status | grep -q "^0 pending" && ok "--status reports nothing pending" || bad "--status"
admin -d mig_a -f "$HERE/tests/rls_check.sql" 2>&1 | grep -q "RLS checks passed" && ok "the resulting database passes the row level security checks" || bad "rls_check"

# a database set up by hand before the runner existed
fresh mig_b
for f in "$HERE"/migrations/000[1-7]*.sql; do admin -d mig_b -f "$f" >/dev/null; done
out=$(DATABASE_URL=$(url mig_b) "$MIG" --baseline 0007 2>&1) && [ "$(count mig_b)" = "$TOTAL" ] && echo "$out" | grep -q "applying 0008" && ok "--baseline marks old migrations without running them, then applies the rest" || { bad "baseline"; echo "$out"; }
[ "$(echo "$out" | grep -c '^applying')" = "$((TOTAL - 7))" ] && ok "only the migrations after the baseline ran" || bad "baseline ran too many"
DATABASE_URL=$(url mig_b) "$MIG" --baseline 07 >/dev/null 2>&1; [ $? -eq 2 ] && ok "a malformed baseline is refused" || bad "malformed baseline accepted"

# a broken migration stops the run and is not recorded
fresh mig_c
BAD="$HERE/migrations/9999_broken_test_only.sql"; echo "create table zz_broken (id int); select * from table_that_does_not_exist;" > "$BAD"
out=$(DATABASE_URL=$(url mig_c) "$MIG" 2>&1); code=$?
rm -f "$BAD"
[ $code -ne 0 ] && ok "a failing migration makes the script fail" || bad "failure ignored"
[ "$(admin -d mig_c -c "select count(*) from schema_migrations where version like '9999%'")" = "0" ] && ok "the failed migration is not recorded as applied" || bad "failed migration recorded"
[ "$(count mig_c)" = "$TOTAL" ] && ok "migrations before the failing one stayed applied" || bad "earlier ones lost"
DATABASE_URL= "$MIG" >/dev/null 2>&1; [ $? -ne 0 ] && ok "refuses to run without DATABASE_URL" || bad "ran without DATABASE_URL"

for d in mig_a mig_b mig_c; do admin -d postgres -c "drop database if exists $d" >/dev/null; done
[ $fail -eq 0 ] && echo "All migration script checks passed." || { echo "SOME CHECKS FAILED"; exit 1; }
