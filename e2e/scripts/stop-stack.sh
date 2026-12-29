#!/usr/bin/env bash
# Stops what start-stack.sh started. Uses the saved process groups only, so it can never match unrelated processes.
RUN=/tmp/primus-e2e
for n in web api ai; do
  if [ -f "$RUN/$n.pid" ]; then
    pid=$(cat "$RUN/$n.pid"); kill -- "-$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true; rm -f "$RUN/$n.pid"
  fi
done
exit 0
