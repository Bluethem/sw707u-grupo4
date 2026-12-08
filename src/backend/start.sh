#!/bin/sh
set -e

/app/api &
API_PID=$!

/app/worker &
WORKER_PID=$!

trap 'kill "$API_PID" "$WORKER_PID" 2>/dev/null; exit 0' TERM INT

while kill -0 "$API_PID" 2>/dev/null && kill -0 "$WORKER_PID" 2>/dev/null; do
  sleep 1
done

kill "$API_PID" "$WORKER_PID" 2>/dev/null || true
wait "$API_PID" "$WORKER_PID" 2>/dev/null || true
