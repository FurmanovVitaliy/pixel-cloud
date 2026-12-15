#!/usr/bin/env bash
# Measures the central services' hot paths on databases of their own (R29, R30): auth's VerifyAccess
# on Postgres and Redis, the hub's station pick among 5 000 stations on Redis. The databases run in
# throwaway containers on loopback ports apart from smoke's and test-go's, and go at the end.
#
# Usage: scripts/load/load.sh [go test flags, default -benchtime=5s -count=3]
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
flags=("$@")
[ ${#flags[@]} -gt 0 ] || flags=(-benchtime=5s -count=3)

tag=pcload
pg_port=35432 redis_auth_port=36379 redis_hub_port=36380
cleanup() { docker rm -f "$tag-postgres" "$tag-redis-auth" "$tag-redis-hub" >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

# The VPS's settings (deploy/vps): Postgres's limits, Redis with a memory limit that refuses writes.
docker run -d --rm --name "$tag-postgres" -e POSTGRES_PASSWORD=load -p "127.0.0.1:$pg_port:5432" postgres:17 \
  -c log_min_duration_statement=200ms -c idle_in_transaction_session_timeout=60s -c shared_buffers=256MB >/dev/null
for svc in auth hub; do
  port_var="redis_${svc}_port"
  docker run -d --rm --name "$tag-redis-$svc" -p "127.0.0.1:${!port_var}:6379" redis:7.4 \
    redis-server --maxmemory 512mb --maxmemory-policy noeviction --appendonly yes --appendfsync everysec >/dev/null
done
for _ in $(seq 60); do docker exec "$tag-postgres" pg_isready -h 127.0.0.1 -q -U postgres && break; sleep 1; done

echo "== auth: VerifyAccess"
(cd "$root/services/auth" && AUTH_LOAD_POSTGRES="postgres://postgres:load@127.0.0.1:$pg_port/postgres?sslmode=disable" \
  AUTH_LOAD_REDIS="127.0.0.1:$redis_auth_port" go test -tags load -run '^$' -bench . -benchmem "${flags[@]}" ./test/load/)

echo "== hub: FindOptimalStations"
(cd "$root/services/hub" && HUB_LOAD_REDIS="127.0.0.1:$redis_hub_port" \
  go test -tags load -run '^$' -bench . -benchmem "${flags[@]}" ./test/load/)
