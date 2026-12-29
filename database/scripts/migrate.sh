#!/usr/bin/env bash
# Applies the SQL files in database/migrations, in order, and remembers which ones have run.
#
#   DATABASE_URL=postgres://... database/scripts/migrate.sh              apply everything not applied yet
#   DATABASE_URL=postgres://... database/scripts/migrate.sh --status     show what is applied and what is waiting
#   DATABASE_URL=postgres://... database/scripts/migrate.sh --baseline 0007
#        for a database that was set up by hand before this script existed: mark every migration up to and including
#        0007 as already applied, without running it, then apply the rest. Check the database really has them first.
#
# Each migration file manages its own transaction, so a failed one leaves nothing half done. The script stops at the
# first failure and does not record it. Run it as a role that is allowed to create tables (on Supabase: the direct
# connection with the postgres role, not the pooled or anon connection).
set -euo pipefail
DIR="$(cd "$(dirname "$0")/../migrations" && pwd)"
: "${DATABASE_URL:?Set DATABASE_URL to the database to migrate}"
sql() { psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 "$@"; }

MODE=apply; BASELINE=""
case "${1:-}" in
  "") ;;
  --status) MODE=status ;;
  --baseline) MODE=apply; BASELINE="${2:?Give the last migration number to mark as applied, for example 0007}" ;;
  *) echo "Unknown option: $1" >&2; exit 2 ;;
esac

# The table that remembers. Row level security is on with no policy, so it can never be read through the public API.
sql -c "create table if not exists schema_migrations (version text primary key, applied_at timestamptz not null default now())" \
    -c "alter table schema_migrations enable row level security"

applied() { sql -tA -c "select 1 from schema_migrations where version = '$1'"; }

if [ -n "$BASELINE" ]; then
  [[ "$BASELINE" =~ ^[0-9]{4}$ ]] || { echo "Baseline must be a four digit migration number, for example 0007" >&2; exit 2; }
  for f in "$DIR"/*.sql; do
    v="$(basename "$f" .sql)"
    if [ "$((10#${v%%_*}))" -le "$((10#$BASELINE))" ]; then
      sql -c "insert into schema_migrations (version) values ('$v') on conflict do nothing"
      echo "marked as applied (not run): $v"
    fi
  done
fi

pending=0
for f in "$DIR"/*.sql; do
  v="$(basename "$f" .sql)"
  if [ -n "$(applied "$v")" ]; then
    [ "$MODE" = status ] && echo "applied  $v"
    continue
  fi
  pending=$((pending + 1))
  if [ "$MODE" = status ]; then echo "PENDING  $v"; continue; fi
  echo "applying $v ..."
  sql -f "$f" -c "insert into schema_migrations (version) values ('$v')"
done
[ "$MODE" = status ] && { echo "$pending pending"; exit 0; }
[ "$pending" -eq 0 ] && echo "Database is up to date." || echo "Done: $pending migration(s) applied."
