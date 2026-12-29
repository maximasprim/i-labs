#!/usr/bin/env bash
# Makes a full, compressed backup of the database with pg_dump, plus a checksum.
#
#   DATABASE_URL=postgres://... database/scripts/backup.sh [output directory]      (default: ./backups)
#
# The backup contains personal data (inquiries, consultation requests, saved assistant conversations, staff accounts).
# The files are created readable by you only. Move them to encrypted, access-controlled storage somewhere other than
# the database host, and delete old ones on a schedule that matches your privacy policy. See docs/backup-recovery.md.
set -euo pipefail
: "${DATABASE_URL:?Set DATABASE_URL to the database to back up}"
OUT="${1:-./backups}"
umask 077
mkdir -p "$OUT"; chmod 700 "$OUT"
FILE="$OUT/primus-$(date -u +%Y%m%dT%H%M%SZ).dump"
pg_dump "$DATABASE_URL" --format=custom --no-owner --no-privileges --file="$FILE"
( cd "$OUT" && sha256sum "$(basename "$FILE")" > "$(basename "$FILE").sha256" )
echo "Backup written: $FILE ($(du -h "$FILE" | cut -f1))"
echo "Checksum:       $FILE.sha256"
echo "Next: prove it can be restored with database/scripts/verify-restore.sh $FILE"
