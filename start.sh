#!/usr/bin/env bash
# Start the whole platform locally. Needs Docker only.
cd "$(dirname "$0")" && exec docker compose -f infra/docker-compose.local.yml up --build "$@"
