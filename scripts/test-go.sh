#!/usr/bin/env bash
# Runs the Go tests of every module with throwaway Postgres and Redis, so the tests that need them
# run instead of skipping, and fails if any test is skipped for a reason not listed in
# allowed_skips, or if a module is under its coverage floors (scripts/coverage.txt). The containers
# are removed at the end, whatever the result.
#
# Usage: scripts/test-go.sh [module...]   (default: all modules)
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
modules=("$@")
[ ${#modules[@]} -gt 0 ] || modules=(common/trust common/utils owner services/auth services/demo services/gateway services/hub station-node)

# Skips by design: a printer of test vectors, GeoIP databases the repository does not carry, and a
# test that needs the user in a second group. Anything else skipped fails the run.
allowed_skips='PRINT_WEBCRYPTO_VECTORS is not set|AUTH_TEST_GEOIP_MMDB is not set|HUB_TEST_GEOIP_MMDB is not set|the test user has no group besides its primary one'

# The ports the auth migrator's test expects by default (main_test.go — testAdminDSN).
pg_port=55432
redis_port=56379
tag="pixel-cloud-test-$$"

# -v: postgres and redis declare volumes, which would otherwise stay behind every run.
cleanup() { docker rm -fv "$tag-postgres" "$tag-redis" >/dev/null 2>&1 || true; }
trap cleanup EXIT

docker run -d --rm --name "$tag-postgres" -e POSTGRES_PASSWORD=test -p "127.0.0.1:$pg_port:5432" postgres:17 >/dev/null
docker run -d --rm --name "$tag-redis" -p "127.0.0.1:$redis_port:6379" redis:7.4 >/dev/null
for _ in $(seq 60); do
    docker exec "$tag-postgres" pg_isready -h 127.0.0.1 -U postgres -q 2>/dev/null && break
    sleep 1
done
docker exec "$tag-postgres" pg_isready -h 127.0.0.1 -U postgres -q

export AUTH_TEST_POSTGRES_DSN="postgres://postgres:test@127.0.0.1:$pg_port/postgres?sslmode=disable"
export AUTH_TEST_REDIS_ADDR="127.0.0.1:$redis_port"
export HUB_TEST_REDIS_ADDR="127.0.0.1:$redis_port"

log="$(mktemp)"
cov="$(mktemp)"
failed=0
for m in "${modules[@]}"; do
    echo "== $m"
    # One package at a time: the packages of a module share the test Redis and Postgres.
    # -json names the test of every line, so parallel tests' output cannot be mixed up.
    (cd "$root/$m" && go test -race -count=1 -p 1 -json -coverprofile="$cov" ./... >"$log" 2>&1) || true
    python3 -I - "$log" "$allowed_skips" <<'PY' || failed=1
import json, re, sys

log, allowed = sys.argv[1], re.compile(sys.argv[2])
out, runs, skips, fails, broken = {}, 0, [], [], []
for line in open(log, encoding="utf-8", errors="replace"):
    try:
        e = json.loads(line)
    except ValueError:
        broken.append(line.rstrip())  # a build error is not JSON
        continue
    key = (e.get("Package"), e.get("Test"))
    act = e.get("Action")
    if act == "output":
        out.setdefault(key, []).append(e.get("Output", ""))
    elif act == "run":
        runs += 1
    elif act == "skip" and e.get("Test"):
        reason = "".join(l for l in out.get(key, []) if not l.startswith(("=== ", "--- ")))
        skips.append((e["Test"], reason.strip()))
    elif act == "fail":
        fails.append(key)

bad = False
for pkg, test in fails:
    if test:  # a package fails because its tests did; its own output only when no test failed
        print(f"--- FAIL: {test} ({pkg})")
        print("".join(out.get((pkg, test), [])[-15:]).rstrip())
        bad = True
    elif not any(p == pkg and t for p, t in fails):
        print(f"FAIL {pkg}")
        print("".join(out.get((pkg, None), [])[-15:]).rstrip())
        bad = True
if broken:
    print("\n".join(broken[-20:]))
    bad = True
not_allowed = [(t, r) for t, r in skips if not allowed.search(r)]
if not_allowed:
    print("   skipped, not allowed:")
    for t, r in not_allowed:
        print(f"     {t}: {r}")
    bad = True
print(f"   tests: {runs} run, {len(skips)} skipped")
sys.exit(1 if bad else 0)
PY
    # The floors of scripts/coverage.txt, for the modules it lists.
    if [ -s "$cov" ]; then
        python3 -I "$root/scripts/coverage.py" "$root/scripts/coverage.txt" "$m" "$(awk '/^module /{print $2; exit}' "$root/$m/go.mod")" "$cov" || failed=1
    fi
    rm -f "$cov"
done
rm -f "$log"

[ "$failed" = 0 ] && echo "all tests ran and passed" || { echo "FAILED"; exit 1; }
