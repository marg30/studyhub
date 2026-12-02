#!/usr/bin/env bash
# Runs the Go tests against a throwaway PostgreSQL in Docker.
set -euo pipefail
id=$(docker run -d --rm -e POSTGRES_PASSWORD=test -p 127.0.0.1:55432:5432 postgres:16)
trap 'docker stop "$id" >/dev/null' EXIT
until docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null; do sleep 1; done
STUDYHUB_TEST_DATABASE_URL="host=127.0.0.1 port=55432 user=postgres password=test dbname=postgres sslmode=disable" \
  go test -race -count=1 ./...
