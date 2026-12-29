#!/usr/bin/env bash
export CERTIFICATE_APPROVER_EMAIL="${CERTIFICATE_APPROVER_EMAIL:-e2e-owner@test.local}"  # test approver only
# Starts everything the browser tests need on this machine: a throwaway Postgres database, the Go API, the Python AI
# service (no LLM key, so it answers from its built-in fallback) and the production build of the website.
# Needs: Postgres running locally, Go, Python 3 with services/ai requirements, Node, and `npm ci` done in apps/web.
# Set NO_WEB=1 to start only the database, API and AI service (enough for the API contract test).
# Usage: e2e/scripts/start-stack.sh        (stop with e2e/scripts/stop-stack.sh; logs and pids are in /tmp/primus-e2e)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
RUN=/tmp/primus-e2e; mkdir -p "$RUN"
export PGPASSWORD="${PGPASSWORD:-pw}"; PGU="${PGUSER:-postgres}"; PGH="${PGHOST:-localhost}"; DB="${E2E_DB:-primus_e2e}"
PSQL=(psql -h "$PGH" -U "$PGU" -v ON_ERROR_STOP=1 -q)
"$ROOT/e2e/scripts/stop-stack.sh" >/dev/null 2>&1 || true

# Refuse to run if something else already answers on our ports: tests against a stale server prove nothing.
for port in 3000 8080 8000; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    echo "Port $port is already in use by another process. Stop it first (it is not one this script started)." >&2; exit 1
  fi
done

echo "==> database $DB (recreated)"
"${PSQL[@]}" -d postgres -c "drop database if exists $DB" -c "create database $DB"
"${PSQL[@]}" -d "$DB" -f "$ROOT/database/tests/supabase_stub.sql"
for f in "$ROOT"/database/migrations/*.sql; do "${PSQL[@]}" -d "$DB" -f "$f"; done
"${PSQL[@]}" -d "$DB" -f "$ROOT/e2e/scripts/seed.sql"

DBURL="postgres://$PGU:$PGPASSWORD@$PGH:5432/$DB?sslmode=disable"
start() { local name=$1; shift; ( setsid nohup "$@" < /dev/null > "$RUN/$name.log" 2>&1 & echo $! > "$RUN/$name.pid" ); }

echo "==> AI service"
( cd "$ROOT/services/ai" && AI_INTERNAL_TOKEN=e2e-internal-token AI_ENV=development start ai python3 -m uvicorn app.main:app --port 8000 )
echo "==> Go API (attachments on, stored in $RUN/uploads)"
rm -rf "$RUN/uploads"
( cd "$ROOT/services/api" && go build -o "$RUN/api" ./cmd/api )
DATABASE_URL="$DBURL" AI_SERVICE_URL=http://127.0.0.1:8000 AI_INTERNAL_TOKEN=e2e-internal-token API_ENV=development \
  ADMIN_DEV_LOGIN=true SUPABASE_JWT_SECRET=e2e-local-secret-e2e-local-secret ASSISTANT_RETENTION_DAYS=30 \
  RATE_LIMIT_PER_MIN=500 CHAT_RATE_LIMIT_PER_MIN=500 UPLOAD_RATE_LIMIT_PER_MIN=500 \
  STORAGE_BACKEND=local STORAGE_LOCAL_DIR="$RUN/uploads" API_ALLOWED_ORIGINS=http://localhost:3000 start api "$RUN/api"
for i in $(seq 1 40); do curl -fs http://localhost:8080/api/v1/health >/dev/null && curl -fs http://localhost:8000/health >/dev/null && break; sleep 1; done
curl -fs http://localhost:8080/api/v1/health >/dev/null || { echo "API did not start, see $RUN/api.log"; exit 1; }

if [ "${NO_WEB:-0}" = "1" ]; then
  for n in ai api; do kill -0 "$(cat "$RUN/$n.pid")" 2>/dev/null || { echo "The $n service stopped right after starting, see $RUN/$n.log" >&2; exit 1; }; done
  echo "stack is up without the website: api http://localhost:8080"; exit 0
fi

echo "==> website (production build)"
cd "$ROOT/apps/web"
export API_BASE_URL=http://localhost:8080 NEXT_PUBLIC_SITE_URL=http://localhost:3000
[ "${SKIP_BUILD:-0}" = "1" ] || npx next build > "$RUN/web-build.log" 2>&1 || { tail -30 "$RUN/web-build.log"; exit 1; }
start web npx next start -p 3000
for i in $(seq 1 40); do curl -fs http://localhost:3000/ >/dev/null && break; sleep 1; done
curl -fs http://localhost:3000/ >/dev/null || { echo "Website did not start, see $RUN/web.log"; exit 1; }
for n in ai api web; do
  kill -0 "$(cat "$RUN/$n.pid")" 2>/dev/null || { echo "The $n service stopped right after starting, see $RUN/$n.log" >&2; exit 1; }
done
echo "stack is up: web http://localhost:3000, api http://localhost:8080"
