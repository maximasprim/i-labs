#!/usr/bin/env bash
# One command for the whole browser test run: starts the stack, runs Playwright, and always shuts the stack down again.
# Usage: e2e/scripts/run-local.sh [playwright arguments]     e.g.  run-local.sh --project=desktop tests/public.spec.ts
# Set SKIP_BUILD=1 to reuse the last production build of the website (faster when only the tests changed).
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
"$ROOT/e2e/scripts/start-stack.sh" || { "$ROOT/e2e/scripts/stop-stack.sh"; exit 1; }
cd "$ROOT/e2e" && npx playwright test "$@"
code=$?
"$ROOT/e2e/scripts/stop-stack.sh"
exit $code
