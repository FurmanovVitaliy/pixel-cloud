#!/usr/bin/env bash
# The smoke run: the whole system from this tree on this machine, and a player's path through it.
#
#   scripts/smoke/smoke.sh up       databases, auth, hub, gateway and a station; waits until the station registered
#   scripts/smoke/smoke.sh test     the player's path (go test -tags e2e ./tests/e2e)
#   scripts/smoke/smoke.sh down     stops it all; --wipe also drops the database
#   scripts/smoke/smoke.sh all      up, test, down (down even when a step fails; SMOKE_KEEP=1 keeps the stack)
#
# Parameters, from the environment or .smoke/env (KEY=value lines):
#   SMOKE_GAMES_DIR       a directory of games the station scans; without it, Wine's Notepad
#                         from the session image is the one game (.smoke/games/notepad)
#   SMOKE_GAME            a part of the name of the game to play, as the library shows it
#                         (required with SMOKE_GAMES_DIR; notepad without it)
#   SMOKE_SESSION_IMAGE   a session image to use instead of building station-node/docker/session
#   SMOKE_KEEP=1          all: leave the stack up after the test
#   SMOKE_STATION=0       no station: the services only, and the test of what they answer and refuse
#                         (for a machine without a GPU, as in CI)
#
# Everything lives in .smoke/. The script never uses sudo, never touches systemd, /etc or
# other containers: the station's containers are named pcsmoke-station-*, its ports are its own.
set -euo pipefail

repo=$(cd "$(dirname "$0")/../.." && pwd)
here=$repo/scripts/smoke
smoke=$repo/.smoke
export SMOKE_DIR=$smoke SMOKE_REPO=$repo

# .smoke/env gives what the environment does not: only SMOKE_ lines, read and never run.
if [[ -f $smoke/env ]]; then
  while IFS='=' read -r key value; do
    [[ $key =~ ^SMOKE_[A-Z_]+$ && -z ${!key:-} ]] && export "$key=$value"
  done <"$smoke/env"
fi

: "${SMOKE_POSTGRES_PORT:=25432}" "${SMOKE_REDIS_PORT:=26379}" "${SMOKE_REDIS_HUB_PORT:=26380}" "${SMOKE_AUTH_PORT:=24044}"
: "${SMOKE_HUB_STATIONS_PORT:=24046}" "${SMOKE_HUB_GATEWAY_PORT:=24047}" "${SMOKE_GATEWAY_PORT:=28000}"
: "${SMOKE_STATION_DEBUG_PORT:=28080}" "${SMOKE_ICE_PORT_MIN:=47400}" "${SMOKE_ICE_PORT_MAX:=47499}"
export SMOKE_POSTGRES_PORT SMOKE_REDIS_PORT SMOKE_REDIS_HUB_PORT SMOKE_AUTH_PORT SMOKE_HUB_STATIONS_PORT SMOKE_HUB_GATEWAY_PORT \
  SMOKE_GATEWAY_PORT SMOKE_STATION_DEBUG_PORT SMOKE_ICE_PORT_MIN SMOKE_ICE_PORT_MAX

# Without a games directory of one's own, the one game is Notepad (games below).
if [[ -z ${SMOKE_GAMES_DIR:-} ]]; then
  SMOKE_GAMES_DIR=$smoke/games SMOKE_GAME=${SMOKE_GAME:-notepad}
  export SMOKE_GAMES_DIR SMOKE_GAME SMOKE_NOTEPAD=1
fi

say() { echo "smoke: $*"; }
die() { echo "smoke: $*" >&2; exit 1; }

compose() { docker compose -p pcsmoke -f "$here/compose.yaml" "$@"; }

# secrets makes the stack's passwords and keys once; they are never printed.
secrets() {
  local file=$smoke/secrets.env
  if [[ ! -f $file ]]; then
    umask 077
    {
      echo "SMOKE_POSTGRES_PASSWORD=$(openssl rand -hex 16)"
      echo "SMOKE_REDIS_PASSWORD=$(openssl rand -hex 16)"
      echo "SMOKE_APP_SECRET=$(openssl rand -base64 48 | tr -d '\n')"
      echo "SMOKE_EMAIL_HMAC_KEY=$(openssl rand -base64 32)"
      echo "SMOKE_EMAIL_ENC_KEY=$(openssl rand -base64 32)"
    } >"$file"
  fi
  # The hub's own Redis came later: a run made before gets its password now.
  grep -q '^SMOKE_REDIS_HUB_PASSWORD=' "$file" || echo "SMOKE_REDIS_HUB_PASSWORD=$(openssl rand -hex 16)" >>"$file"
  # auth's own database role came later too.
  grep -q '^SMOKE_POSTGRES_AUTH_PASSWORD=' "$file" || echo "SMOKE_POSTGRES_AUTH_PASSWORD=$(openssl rand -hex 16)" >>"$file"
  set -a
  # shellcheck source=/dev/null # made just above, by this script
  . "$file"
  set +a
}

# certs: from a CA of the smoke run's own. mkcert -install is never run, so nothing is added to
# the system's trust; the test trusts .smoke/ca/rootCA.pem. cert.pem is the site's (the gateway's
# HTTPS); auth, hub and gateway get one each, named spiffe://pixelcloud/<service>, which they show
# each other as clients (mutual TLS, the rule "method -> caller").
certs() {
  command -v mkcert >/dev/null || die "mkcert is needed (https://github.com/FiloSottile/mkcert)"
  mkdir -p "$smoke/ca" "$smoke/tls"
  [[ -f $smoke/tls/cert.pem ]] || CAROOT=$smoke/ca mkcert -cert-file "$smoke/tls/cert.pem" \
    -key-file "$smoke/tls/key.pem" localhost 127.0.0.1 >/dev/null 2>&1
  local svc
  for svc in auth hub gateway; do
    [[ -f $smoke/tls/$svc.pem ]] || CAROOT=$smoke/ca mkcert -client -cert-file "$smoke/tls/$svc.pem" \
      -key-file "$smoke/tls/$svc.key" localhost 127.0.0.1 "spiffe://pixelcloud/$svc" >/dev/null 2>&1
  done
}

# render writes .smoke/conf/<name>.yaml from the template, with only the SMOKE_ variables.
render() {
  local name=$1 out=$smoke/conf/$1.yaml vars
  vars=$(grep -o '\${SMOKE_[A-Z_]*}' "$here/templates/$name.yaml" | sort -u | tr -d '\n')
  for v in $(grep -o 'SMOKE_[A-Z_]*' <<<"$vars" | sort -u); do
    [[ -n ${!v:-} ]] || die "render $name: $v is not set"
  done
  envsubst "$vars" <"$here/templates/$name.yaml" >"$out"
  chmod 600 "$out"
}

build() {
  say "building the services and the station"
  mkdir -p "$smoke/bin"
  (cd "$repo" && go build -o "$smoke/bin/auth" ./services/auth/cmd/auth &&
    go build -o "$smoke/bin/migrator" ./services/auth/cmd/migrator &&
    go build -o "$smoke/bin/invite" ./services/auth/cmd/invite &&
    go build -o "$smoke/bin/hub" ./services/hub/cmd/hub &&
    go build -o "$smoke/bin/gateway" ./services/gateway/cmd/gateway &&
    go build -o "$smoke/bin/station" ./station-node/cmd)
}

session_image() {
  if [[ -n ${SMOKE_SESSION_IMAGE:-} ]]; then
    docker image inspect "$SMOKE_SESSION_IMAGE" >/dev/null 2>&1 || die "no image $SMOKE_SESSION_IMAGE"
    return
  fi
  # Tagged by the tree of the image's directory: an unchanged one is not built again.
  local tree
  tree=$(git -C "$repo" rev-parse --short=12 HEAD:station-node/docker/session)
  git -C "$repo" diff --quiet HEAD -- station-node/docker/session || tree=$tree-dirty
  export SMOKE_SESSION_IMAGE=pixel-cloud/session:smoke-circle-$tree
  if [[ $tree == *-dirty ]] || ! docker image inspect "$SMOKE_SESSION_IMAGE" >/dev/null 2>&1; then
    local previous
    previous=$(docker image inspect --format '{{.Id}}' "$SMOKE_SESSION_IMAGE" 2>/dev/null || true)
    say "building the session image $SMOKE_SESSION_IMAGE (the first build takes long)"
    docker build --target circle -t "$SMOKE_SESSION_IMAGE" "$repo/station-node/docker/session" \
      >"$smoke/logs/session-image.log" 2>&1 || die "the session image did not build: $smoke/logs/session-image.log"
    # Every tree of the image is 2.5 GB more: only the one the tests run stays, and a dirty
    # tree's rebuild drops the image it replaced.
    docker images --format '{{.Repository}}:{{.Tag}}' pixel-cloud/session | grep '^pixel-cloud/session:smoke-circle-' \
      | grep -vFx "$SMOKE_SESSION_IMAGE" | xargs -r docker image rm >/dev/null 2>&1 || true
    if [[ -n $previous && $previous != "$(docker image inspect --format '{{.Id}}' "$SMOKE_SESSION_IMAGE")" ]]; then
      docker image rm "$previous" >/dev/null 2>&1 || true
    fi
  fi
}

# notepad puts Wine's Notepad from the session image in .smoke/games/notepad: a Windows program
# that runs through the image's Proton, shows a window and needs no game files.
notepad() {
  [[ ${SMOKE_NOTEPAD:-} == 1 && ! -f $SMOKE_GAMES_DIR/notepad/notepad.exe ]] || return 0
  local id
  mkdir -p "$SMOKE_GAMES_DIR/notepad"
  id=$(docker create --entrypoint true "$SMOKE_SESSION_IMAGE")
  docker cp "$id:/opt/proton/files/lib/wine/x86_64-windows/notepad.exe" "$SMOKE_GAMES_DIR/notepad/notepad.exe" >/dev/null
  docker rm "$id" >/dev/null
}

# start runs a process in the background: its log in .smoke/logs, its pid in .smoke/run.
start() {
  local name=$1
  shift
  setsid "$@" >>"$smoke/logs/$name.log" 2>&1 </dev/null &
  echo $! >"$smoke/run/$name.pid"
}

alive() { [[ -f $smoke/run/$1.pid ]] && kill -0 "$(cat "$smoke/run/$1.pid")" 2>/dev/null; }

# wait_port waits for a process to listen, and gives up as soon as the process is gone.
wait_port() {
  local name=$1 port=$2
  for _ in $(seq 60); do
    (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null && return
    alive "$name" || { tail -20 "$smoke/logs/$name.log" >&2; die "$name stopped; its log: $smoke/logs/$name.log"; }
    sleep 1
  done
  tail -20 "$smoke/logs/$name.log" >&2
  die "$name does not listen on $port"
}

wait_station() {
  local log=$smoke/logs/station.log
  for _ in $(seq 90); do
    grep -q "station registered successfully" "$log" && return
    grep -q "STANDALONE" "$log" && { grep -iE "failed to (get location|register)" "$log" | tail -3 >&2
      die "the station did not reach the hub and runs standalone; its log: $log"; }
    alive station || { tail -20 "$log" >&2; die "the station stopped; its log: $log"; }
    sleep 1
  done
  die "the station did not register in 90 s; its log: $log"
}

stop_processes() {
  local name pid
  for name in station gateway hub auth; do
    [[ -f $smoke/run/$name.pid ]] || continue
    pid=$(cat "$smoke/run/$name.pid")
    if kill -0 "$pid" 2>/dev/null; then
      kill -TERM "$pid" 2>/dev/null || true
      for _ in $(seq 10); do kill -0 "$pid" 2>/dev/null || break; sleep 1; done
      kill -KILL "$pid" 2>/dev/null || true
    fi
    rm -f "$smoke/run/$name.pid"
  done
}

# remove_sessions removes the smoke station's containers, and only them. A station that stops
# removes its own as well, and Docker refuses a second removal of a container while the first runs:
# so it tries again until none is left.
remove_sessions() {
  local ids
  for _ in {1..30}; do
    ids=$(docker ps -aq --filter name='^pcsmoke-station-')
    [[ -n $ids ]] || return 0
    docker rm -f $ids >/dev/null 2>&1 || true
    sleep 1
  done
  die "the station's containers are still there: $ids"
}

params() {
  [[ -n ${SMOKE_GAME:-} ]] || die "SMOKE_GAME: the name of the game in SMOKE_GAMES_DIR to play, or a part of it (env or .smoke/env)"
  [[ ${SMOKE_NOTEPAD:-} == 1 || -d $SMOKE_GAMES_DIR ]] || die "SMOKE_GAMES_DIR: no directory $SMOKE_GAMES_DIR"
}

up() {
  params
  mkdir -p "$smoke"/{conf,logs,run,data/saves,data/reports,station/users,station/run}
  stop_processes
  remove_sessions
  : >"$smoke/logs/auth.log"; : >"$smoke/logs/hub.log"; : >"$smoke/logs/gateway.log"; : >"$smoke/logs/station.log"
  secrets
  certs
  build
  if [[ ${SMOKE_STATION:-1} != 0 ]]; then
    session_image
    notepad
    render station
  fi
  for c in auth hub gateway; do render "$c"; done

  say "databases"
  compose up -d --wait --remove-orphans >"$smoke/logs/compose.log" 2>&1 || die "the databases did not start: $smoke/logs/compose.log"
  # The migrations as the administrator, as auth-migrate on the VPS: they make auth's role.
  (umask 077 && printf '%s' "$SMOKE_POSTGRES_PASSWORD" >"$smoke/postgres-admin-password")
  PIXELCLOUD_PG_ADMIN_USER=postgres PIXELCLOUD_PG_ADMIN_PASSWORD_FILE=$smoke/postgres-admin-password \
    "$smoke/bin/migrator" -config "$smoke/conf/auth.yaml" -migrations-path "$repo/services/auth/migrations" \
    >>"$smoke/logs/migrator.log" 2>&1 || die "migrations failed: $smoke/logs/migrator.log"

  say "auth, hub, gateway"
  start auth "$smoke/bin/auth" -config "$smoke/conf/auth.yaml"
  wait_port auth "$SMOKE_AUTH_PORT"
  start hub "$smoke/bin/hub" -config "$smoke/conf/hub.yaml"
  wait_port hub "$SMOKE_HUB_GATEWAY_PORT"
  start gateway "$smoke/bin/gateway" -config "$smoke/conf/gateway.yaml"
  wait_port gateway "$SMOKE_GATEWAY_PORT"

  if [[ ${SMOKE_STATION:-1} == 0 ]]; then
    say "up without a station: https://127.0.0.1:$SMOKE_GATEWAY_PORT"
    return
  fi

  say "station (image $SMOKE_SESSION_IMAGE)"
  # The station finds the session scripts relative to the directory it runs in.
  (cd "$repo" && start station "$smoke/bin/station" -config "$smoke/conf/station.yaml")
  wait_station
  say "up: https://127.0.0.1:$SMOKE_GATEWAY_PORT"
}

test_run() {
  params
  secrets
  export SMOKE_SITE=https://127.0.0.1:$SMOKE_GATEWAY_PORT
  # Without a station only what the services answer by themselves; with one, that and a whole play.
  local tests='^(TestSmoke|TestSmokeServices|TestAccessMatrix|TestServiceCallers|TestRefreshRotation)$'
  [[ ${SMOKE_STATION:-1} == 0 ]] && tests='^(TestSmokeServices|TestAccessMatrix|TestServiceCallers|TestRefreshRotation)$'
  (cd "$repo/tests/e2e" && GOWORK=off go test -tags e2e -run "$tests" -v -count=1 -timeout 15m .)
}

# collect keeps what a failed run leaves: the processes' logs, the session's container log and
# the configs without their secrets.
collect() {
  local out
  out=$smoke/runs/$(date -u +%Y%m%dT%H%M%SZ)
  mkdir -p "$out"
  cp "$smoke"/logs/*.log "$out/" 2>/dev/null || true
  for id in $(docker ps -aq --filter name='^pcsmoke-station-'); do
    docker logs "$id" >"$out/container-$id.log" 2>&1 || true
  done
  cp -r "$smoke/station/last-session-logs" "$out/" 2>/dev/null || true
  cp -r "$smoke/data/reports" "$out/" 2>/dev/null || true
  for f in "$smoke"/conf/*.yaml; do
    sed -E "s/^(\s*(secret|password|hmac_key|enc_key):).*/\1 '***'/" "$f" >"$out/$(basename "$f")"
  done
  say "the run's logs: $out"
}

down() {
  stop_processes
  remove_sessions
  if [[ ${1:-} == --wipe ]]; then
    compose down -v >/dev/null 2>&1 || true
    rm -rf "$smoke/data" "$smoke/station"
  else
    compose down >/dev/null 2>&1 || true
  fi
  say "down"
}

case ${1:-} in
up) up ;;
test) test_run || { collect; exit 1; } ;;
down) shift; down "$@" ;;
all)
  # die exits from inside up as well: the trap still collects the logs and takes the stack down.
  finish() {
    local status=$?
    trap - EXIT
    [[ $status == 0 ]] || collect
    if [[ ${SMOKE_KEEP:-} == 1 ]]; then say "kept up (SMOKE_KEEP=1)"; else down; fi
    exit "$status"
  }
  trap finish EXIT
  up
  test_run
  ;;
*) sed -n '2,16p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
