#!/usr/bin/env bash
# Tests backup.sh and verify-restore.sh against a throwaway local Postgres (needs a superuser connection).
set -uo pipefail
HERE="$(cd "$(dirname "$0")/.." && pwd)"
H="${PGHOST:-localhost}"; U="${PGUSER:-postgres}"; P="${PGPASSWORD:-pw}"
admin() { PGPASSWORD="$P" psql -h "$H" -U "$U" -X -q -tA -v ON_ERROR_STOP=1 "$@"; }
url() { echo "postgres://$U:$P@$H:5432/$1?sslmode=disable"; }
fail=0; ok() { echo "  ok   $1"; }; bad() { echo "  FAIL $1"; fail=1; }
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"; admin -d postgres -c "drop database if exists bk_src" >/dev/null 2>&1' EXIT

admin -d postgres -c "drop database if exists bk_src" -c "create database bk_src" >/dev/null
admin -d bk_src -f "$HERE/tests/supabase_stub.sql" >/dev/null
DATABASE_URL=$(url bk_src) "$HERE/scripts/migrate.sh" >/dev/null
admin -d bk_src -c "insert into articles (slug,title,excerpt,body_md,status) values ('bk-1','Backup test','x','body','draft'); insert into assistant_conversations (session_id, expires_at, message_count) values ('bkcheck_session_0000000000', now()+interval '1 day', 2)" >/dev/null

echo "backup.sh and verify-restore.sh"
out=$(DATABASE_URL=$(url bk_src) "$HERE/scripts/backup.sh" "$TMP/b" 2>&1) && ok "a backup is written" || { bad "backup failed"; echo "$out"; }
DUMP=$(ls "$TMP"/b/*.dump 2>/dev/null | head -1)
[ -s "$DUMP" ] && [ -s "$DUMP.sha256" ] && ok "the backup and its checksum exist" || bad "missing files"
[ "$(stat -c %a "$DUMP")" = "600" ] && [ "$(stat -c %a "$TMP/b")" = "700" ] && ok "the files are readable by the owner only" || bad "file permissions are too open ($(stat -c %a "$DUMP") / $(stat -c %a "$TMP/b"))"

export ADMIN_DATABASE_URL=$(url postgres)
out=$("$HERE/scripts/verify-restore.sh" "$DUMP" "$(url bk_src)" 2>&1); code=$?
[ $code -eq 0 ] && echo "$out" | grep -q "Restore drill passed" && ok "a good backup passes the restore drill, compared with its source" || { bad "drill on a good backup"; echo "$out"; }
echo "$out" | grep -q "applied migrations match" && echo "$out" | grep -q "policies match" && ok "the drill checked migrations, tables, row level security and policies" || bad "drill checks missing"
[ "$(admin -d postgres -c "select count(*) from pg_database where datname like 'restore_drill_%'")" = "0" ] && ok "the scratch database is removed afterwards" || bad "scratch database left behind"
"$HERE/scripts/verify-restore.sh" "$DUMP" >/dev/null 2>&1 && ok "the drill also works without a source to compare with" || bad "drill without source"

# the restored data really is there
SCR=bk_chk; admin -d postgres -c "drop database if exists $SCR" -c "create database $SCR" >/dev/null
pg_restore --dbname="$(url $SCR)" --no-owner --no-privileges "$DUMP" 2>/dev/null
[ "$(admin -d $SCR -c "select count(*) from articles where slug='bk-1'")" = "1" ] && [ "$(admin -d $SCR -c "select count(*) from assistant_conversations")" = "1" ] && ok "rows come back after a restore" || bad "rows missing after restore"
admin -d postgres -c "drop database if exists $SCR" >/dev/null

# damage is detected
cp "$DUMP" "$TMP/damaged.dump"; cp "$DUMP.sha256" "$TMP/damaged.dump.sha256"; sed -i 's/primus-[^ ]*/damaged.dump/' "$TMP/damaged.dump.sha256"
printf 'x' | dd of="$TMP/damaged.dump" bs=1 seek=300 conv=notrunc 2>/dev/null
"$HERE/scripts/verify-restore.sh" "$TMP/damaged.dump" >/dev/null 2>&1; [ $? -ne 0 ] && ok "a damaged backup file is rejected" || bad "damaged backup accepted"
# damage that pg_restore itself would not notice: only the checksum can catch it
cp "$DUMP" "$TMP/tampered.dump"; sed 's/primus-[^ ]*/tampered.dump/' "$DUMP.sha256" > "$TMP/tampered.dump.sha256"
printf 'appended-after-the-backup' >> "$TMP/tampered.dump"
out=$("$HERE/scripts/verify-restore.sh" "$TMP/tampered.dump" 2>&1); [ $? -ne 0 ] && echo "$out" | grep -q "does not match its checksum" && ok "a file changed after it was backed up is caught by its checksum" || bad "tampered backup accepted"
head -c 200 "$DUMP" > "$TMP/truncated.dump"
out=$("$HERE/scripts/verify-restore.sh" "$TMP/truncated.dump" 2>&1); [ $? -ne 0 ] && echo "$out" | grep -q "FAIL restore failed" && ok "a truncated backup (no checksum) fails and says the restore failed" || bad "truncated backup accepted or wrongly reported"
"$HERE/scripts/verify-restore.sh" "$TMP/missing.dump" >/dev/null 2>&1; [ $? -ne 0 ] && ok "a missing file is refused" || bad "missing file accepted"

# a source whose recorded migrations changed since the backup is flagged
admin -d bk_src -c "update schema_migrations set version = version || '_x' where version like '0008%'" >/dev/null
out=$("$HERE/scripts/verify-restore.sh" "$DUMP" "$(url bk_src)" 2>&1); [ $? -ne 0 ] && echo "$out" | grep -q "FAIL applied migrations differ" && ok "a difference in applied migrations fails the drill" || { bad "migration difference not detected"; echo "$out"; }
admin -d bk_src -c "update schema_migrations set version = replace(version, '_x', '') where version like '0008%'" >/dev/null

# a source that has changed in structure since the backup is flagged
admin -d bk_src -c "drop policy staff_read_conversations on assistant_conversations" >/dev/null
out=$("$HERE/scripts/verify-restore.sh" "$DUMP" "$(url bk_src)" 2>&1); [ $? -ne 0 ] && echo "$out" | grep -q "FAIL policies differ" && ok "a difference in row level security policies fails the drill" || { bad "policy difference not detected"; echo "$out"; }
DATABASE_URL= "$HERE/scripts/backup.sh" "$TMP/x" >/dev/null 2>&1; [ $? -ne 0 ] && ok "backup refuses to run without DATABASE_URL" || bad "backup ran without DATABASE_URL"

[ $fail -eq 0 ] && echo "All backup checks passed." || { echo "SOME CHECKS FAILED"; exit 1; }
