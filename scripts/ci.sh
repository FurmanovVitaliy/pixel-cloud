#!/usr/bin/env bash
# The project's checks, the same here and in CI (.github/workflows/ci.yml). A change is ready
# when they all pass.
#
#   scripts/ci.sh              every stage
#   scripts/ci.sh go-lint ...  only those stages
#
# Stages: proto go-lint go-dead go-test go-vuln images frontend tv shell secrets docs smoke
#   smoke runs the services without a station (SMOKE_STATION=0); a whole play needs a GPU and
#   runs by hand: scripts/smoke/smoke.sh all
#
# Tools are pinned: Go tools run with `go run <tool>@<version>`, shellcheck and gitleaks from their
# images when they are not installed in that version.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

GOLANGCI_LINT=github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK=golang.org/x/vuln/cmd/govulncheck@v1.10.0
# v0.30.0 fails on the syntax of Go 1.27.
DEADCODE=golang.org/x/tools/cmd/deadcode@v0.53.0
BUF=github.com/bufbuild/buf/cmd/buf@v1.76.0
SHELLCHECK_IMAGE=koalaman/shellcheck:v0.10.0
GITLEAKS_VERSION=8.30.1
GRADLE_VERSION=9.9.4
JAVA_VERSION=temurin-17

# The modules of go.work, and tests/e2e, which lives outside it (GOWORK=off).
go_modules=(common/trust common/utils common/protos owner services/auth services/demo services/gateway services/hub station-node)
# The programs refactored to the style (docs: p. 12): no code their main cannot reach. A module
# enters this list when it is refactored, as it enters scripts/coverage.txt.
dead_free=(owner services/auth services/demo services/gateway services/hub station-node)

say() { printf '\n== %s\n' "$*"; }

golangci_lint() {
  if command -v golangci-lint >/dev/null && golangci-lint version 2>/dev/null | grep -q ' 2\.15\.0 '; then
    golangci-lint "$@"
  else
    go run "$GOLANGCI_LINT" "$@"
  fi
}

stage_proto() {
  say "buf lint"
  (cd common/protos && go run "$BUF" lint)
  # A change to the protos must not break what installed stations and the clients speak. Against
  # BUF_AGAINST (CI: the base branch), else the last commit, so uncommitted changes are checked.
  say "buf breaking against ${BUF_AGAINST:-the last commit}"
  (cd common/protos && go run "$BUF" breaking --against "${BUF_AGAINST:-$root/.git#ref=HEAD,subdir=common/protos}")
}

stage_go_lint() {
  for m in "${go_modules[@]}"; do
    say "golangci-lint $m"
    (cd "$m" && golangci_lint run ./...)
  done
  say "golangci-lint tests/e2e"
  (cd tests/e2e && GOWORK=off golangci_lint run --build-tags e2e ./...)
}

stage_go_dead() {
  for m in "${dead_free[@]}"; do
    say "deadcode $m"
    out=$(cd "$m" && go run "$DEADCODE" ./...)
    [[ -z "$out" ]] || { echo "$out"; return 1; }
  done
}

stage_go_test() {
  say "go test -race (with Postgres and Redis)"
  scripts/test-go.sh
  say "go test tests/e2e (unit tests; the smoke stage runs the rest)"
  (cd tests/e2e && GOWORK=off go test -race -count=1 ./...)
}

stage_go_vuln() {
  for m in "${go_modules[@]}"; do
    say "govulncheck $m"
    (cd "$m" && go run "$GOVULNCHECK" ./...)
  done
  say "govulncheck tests/e2e"
  (cd tests/e2e && GOWORK=off go run "$GOVULNCHECK" -tags e2e ./...)
}

stage_images() {
  for s in auth demo gateway hub; do
    say "image $s"
    docker build -q -f "services/$s/Dockerfile" -t "pixel-cloud-ci/$s" . >/dev/null
  done
  docker rmi -f pixel-cloud-ci/auth pixel-cloud-ci/demo pixel-cloud-ci/gateway pixel-cloud-ci/hub >/dev/null
  say "station binary"
  go build -o /dev/null ./station-node/cmd
}

stage_frontend() {
  say "frontend: install, lint, format, dead, test, build"
  (cd frontend && npm ci --no-audit --no-fund && npm run lint && npm run format:check && npm run dead && npx vitest run)
  # The CSS build only warns about a selector it cannot make, and the browser then drops the rule:
  # a variant written so that Tailwind splits it half works. Its warning fails the stage.
  local build
  build=$(cd frontend && npm run build 2>&1) || { echo "$build"; return 1; }
  echo "$build"
  if grep -q "while optimizing generated CSS" <<<"$build"; then
    echo "the CSS build warned: a selector or a variant above is broken" >&2
    return 1
  fi
  # Bundle size budget (R25): gzipped JS <= 225 KiB, CSS <= 25 KiB (220 until 2026-12-20: AV1 support went 0.1 KiB over).
  python3 -c '
import gzip, glob, sys
js = sum(len(gzip.compress(open(p, "rb").read())) for p in glob.glob("frontend/dist/assets/*.js"))
css = sum(len(gzip.compress(open(p, "rb").read())) for p in glob.glob("frontend/dist/assets/*.css"))
print(f"bundle gzip: js={js/1024:.1f} KiB, css={css/1024:.1f} KiB")
if js > 225 * 1024 or css > 25 * 1024:
    sys.exit(f"bundle budget exceeded: js={js} css={css}")
'
}

stage_tv() {
  say "tv-native: unit tests and a debug build"
  # Gradle 9.9.4 on Java 17: by mise where it is (as tv-native/README.md builds), else the
  # gradle on PATH (CI sets it up in that version).
  local gradle=(gradle)
  command -v mise >/dev/null && gradle=(mise exec "gradle@$GRADLE_VERSION" "java@$JAVA_VERSION" -- gradle)
  # Kotlin compiles inside Gradle: its own daemon would outlive the run by hours.
  (cd tv-native && "${gradle[@]}" --no-daemon -q -Pkotlin.compiler.execution.strategy=in-process \
    ktlintCheck detekt testDebugUnitTest assembleDebug)
}

stage_shell() {
  say "shellcheck"
  local scripts
  mapfile -t scripts < <(git ls-files '*.sh')
  if command -v shellcheck >/dev/null && shellcheck --version | grep -q 'version: 0.10.0'; then
    shellcheck -S warning "${scripts[@]}"
  else
    docker run --rm -v "$root:/mnt:ro" -w /mnt "$SHELLCHECK_IMAGE" -S warning "${scripts[@]}"
  fi
}

stage_secrets() {
  say "gitleaks over the tracked files"
  # Only what git tracks: ignored local files (.smoke, configs with real values) are not the repository.
  local tree
  tree=$(mktemp -d)
  trap 'rm -rf "$tree"' RETURN
  git archive HEAD | tar -x -C "$tree"
  git diff HEAD --binary | (cd "$tree" && git apply --allow-empty 2>/dev/null || true)
  if command -v gitleaks >/dev/null && gitleaks version | grep -q "$GITLEAKS_VERSION"; then
    gitleaks dir --no-banner --redact "$tree"
  else
    docker run --rm -v "$tree:/scan:ro" "ghcr.io/gitleaks/gitleaks:v$GITLEAKS_VERSION" dir --no-banner --redact /scan
  fi
}

stage_smoke() {
  say "smoke without a station"
  SMOKE_STATION=0 scripts/smoke/smoke.sh all
}

stage_docs() {
  say "documentation links and metadata"
  python3 scripts/check-docs.py
}

all=(proto go-lint go-dead go-test go-vuln images frontend tv shell secrets docs smoke)
stages=("$@")
[[ ${#stages[@]} -gt 0 ]] || stages=("${all[@]}")

for s in "${stages[@]}"; do
  fn="stage_${s//-/_}"
  declare -F "$fn" >/dev/null || { echo "ci: unknown stage $s (stages: ${all[*]})" >&2; exit 2; }
done

for s in "${stages[@]}"; do
  "stage_${s//-/_}"
done
printf '\nci: all of %s passed\n' "${stages[*]}"
