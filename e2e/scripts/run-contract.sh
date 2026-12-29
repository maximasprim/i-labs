#!/usr/bin/env bash
export MPESA_BASE_URL=http://127.0.0.1:9911 STRIPE_BASE_URL=http://127.0.0.1:9911 MPESA_CONSUMER_KEY=k MPESA_CONSUMER_SECRET=s MPESA_SHORTCODE=174379 MPESA_PASSKEY=p MPESA_CALLBACK_SECRET=cbsecret API_PUBLIC_URL=http://localhost:8080 STRIPE_SECRET_KEY=sk_test STRIPE_WEBHOOK_SECRET=whsec_test
export CALENDAR_FEED_TOKEN=contract-calendar-token-0123456789
export CERTIFICATE_APPROVER_EMAIL="${CERTIFICATE_APPROVER_EMAIL:-e2e-owner@test.local}"  # test approver only
# Starts the database, API and AI service (no website needed), runs the API contract test, and stops everything.
#   e2e/scripts/run-contract.sh
# Needs the same things as start-stack.sh, plus: pip install pyyaml jsonschema openapi-spec-validator
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
# The contract test switches the assistant between providers, which needs one to be configured. This key is not real:
# switching makes no call to the provider, and chats fall back to built-in answers (the short timeout keeps that quick).
export OPENAI_API_KEY="${OPENAI_API_KEY:-contract-test-not-a-real-key}" AI_REQUEST_TIMEOUT_SECONDS="${AI_REQUEST_TIMEOUT_SECONDS:-3}"
NO_WEB=1 "$ROOT/e2e/scripts/start-stack.sh" || { "$ROOT/e2e/scripts/stop-stack.sh"; exit 1; }
python3 "$ROOT/services/api/contract/check_contract.py"
code=$?
"$ROOT/e2e/scripts/stop-stack.sh"
exit $code
