#!/usr/bin/env bash
# Runs as the session user that docker run --user sets: the container has no root step and
# no capabilities, its root file system is read-only and /tmp is a tmpfs. The groups
# of the GPU and input devices come from docker run --group-add.
set -euo pipefail

log() { echo "[session-init] $*" >&2; }

SESSION_HOME="/home/player"

if [ "$(id -u)" = "0" ]; then
    log "the session must not run as root: start the container with --user"
    exit 1
fi
if [ ! -d "$SESSION_HOME" ] || [ ! -w "$SESSION_HOME" ]; then
    log "user directory is not mounted writable at $SESSION_HOME"
    exit 1
fi

# /etc/passwd and /etc/group point into /tmp: the session's uid is not known in advance.
{ cat /etc/passwd.image; echo "player:x:$(id -u):$(id -g):PixelCloud player:$SESSION_HOME:/bin/bash"; } >/tmp/passwd
{ cat /etc/group.image; echo "player:x:$(id -g):"; } >/tmp/group

# A machine id, which Steam's runtime needs for its D-Bus: the player's own, kept with
# their data, so that Steam sees the same machine in each of their sessions.
if [ ! -s "$SESSION_HOME/.machine-id" ]; then
    dbus-uuidgen >"$SESSION_HOME/.machine-id"
fi
cp "$SESSION_HOME/.machine-id" /tmp/machine-id

# Files the game writes stay readable and writable for the station through their group.
umask 0007

export HOME="$SESSION_HOME" USER=player LOGNAME=player
XDG_RUNTIME_DIR="/tmp/runtime-$(id -u)"
export XDG_RUNTIME_DIR
# shellcheck disable=SC2174 # one level: /tmp is there
mkdir -p -m 0700 "$XDG_RUNTIME_DIR"
# Xwayland refuses the socket directory without the sticky bit. The steam mode's /tmp is the
# image's, where the directory is root's and already right.
mkdir -p /tmp/.X11-unix
[ "$(stat -c %a /tmp/.X11-unix)" = 1777 ] || chmod 1777 /tmp/.X11-unix

exec /opt/pixel-cloud/session.sh
