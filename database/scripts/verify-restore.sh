#!/usr/bin/env bash
# A restore drill. Restores a backup into a throwaway scratch database and checks the result. It never touches the
# database the backup came from, and it deletes the scratch database at the end.
#
#   ADMIN_DATABASE_URL=postgres://.../postgres  database/scripts/verify-restore.sh backups/primus-XXXX.dump [SOURCE_DATABASE_URL]
#
# ADMIN_DATABASE_URL must connect to a maintenance database on a server where a new database may be created.
# Never point it at production. Use a local or scratch server. If SOURCE_DATABASE_URL is given, the restored copy is
# also compared with it (tables, row level security and policies must match exactly; row counts are reported, and
# differences are only warnings because the source may have changed since the backup).
set -euo pipefail
DUMP="${1:?Give the path of the backup file}"
: "${ADMIN_DATABASE_URL:?Set ADMIN_DATABASE_URL (a scratch server, never production)}"
SRC="${2:-}"
[ -f "$DUMP" ] || { echo "No such file: $DUMP" >&2; exit 2; }

if [ -f "$DUMP.sha256" ]; then
  ( cd "$(dirname "$DUMP")" && sha256sum --check --status "$(basename "$DUMP").sha256" ) && echo "ok   checksum matches" || { echo "FAIL the backup file does not match its checksum (damaged or altered)"; exit 1; }
else
  echo "warn no checksum file next to the backup"
fi

SCRATCH="restore_drill_$(date -u +%Y%m%d%H%M%S)_$$"
admin() { psql "$ADMIN_DATABASE_URL" -X -q -tA -v ON_ERROR_STOP=1 "$@"; }
scratch_url() { python3 - "$ADMIN_DATABASE_URL" "$SCRATCH" <<'PY'
import sys, urllib.parse as u
p = u.urlsplit(sys.argv[1]); print(u.urlunsplit((p.scheme, p.netloc, "/" + sys.argv[2], p.query, "")))
PY
}
cleanup() { admin -c "drop database if exists \"$SCRATCH\" with (force)" >/dev/null 2>&1 || true; }
trap cleanup EXIT
admin -c "create database \"$SCRATCH\"" >/dev/null
SURL="$(scratch_url)"
if pg_restore --dbname="$SURL" --no-owner --no-privileges --exit-on-error "$DUMP" 2>/tmp/restore-drill.err; then echo "ok   backup restored into a scratch database"; else echo "FAIL restore failed:"; head -5 /tmp/restore-drill.err; exit 1; fi

q() { psql "$1" -X -q -tA -v ON_ERROR_STOP=1 -c "$2"; }
tables="select count(*) from pg_tables where schemaname = 'public'"
norls="select count(*) from pg_tables where schemaname = 'public' and not rowsecurity"
pols="select count(*) from pg_policies where schemaname = 'public'"
fail=0
echo "     restored: $(q "$SURL" "$tables") tables, $(q "$SURL" "$pols") policies"
if [ "$(q "$SURL" "$tables")" = "0" ]; then echo "FAIL the restored database has no tables"; fail=1; fi
if [ -n "$SRC" ]; then
  for pair in "tables|$tables" "tables without row level security|$norls" "policies|$pols"; do
    label="${pair%%|*}"; query="${pair#*|}"; a="$(q "$SRC" "$query")"; b="$(q "$SURL" "$query")"
    if [ "$a" = "$b" ]; then echo "ok   $label match ($a)"; else echo "FAIL $label differ: source $a, restored $b"; fail=1; fi
  done
  if [ "$(q "$SRC" "select string_agg(version, ',' order by version) from schema_migrations" 2>/dev/null || true)" = "$(q "$SURL" "select string_agg(version, ',' order by version) from schema_migrations" 2>/dev/null || true)" ]; then echo "ok   applied migrations match"; else echo "FAIL applied migrations differ"; fail=1; fi
  for t in $(q "$SRC" "select tablename from pg_tables where schemaname='public' order by 1"); do
    a="$(q "$SRC" "select count(*) from public.\"$t\"")"; b="$(q "$SURL" "select count(*) from public.\"$t\"")"
    [ "$a" = "$b" ] || echo "warn $t: source has $a rows, restored copy has $b (the source may have changed since the backup)"
  done
fi
[ "$fail" -eq 0 ] && echo "Restore drill passed." || { echo "RESTORE DRILL FAILED"; exit 1; }
