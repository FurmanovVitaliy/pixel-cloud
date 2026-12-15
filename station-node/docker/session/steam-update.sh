#!/usr/bin/env bash
# Brings the station's Steam client up to date: Steam's bootstrapper on a virtual
# display, nobody signed in, until the client has downloaded and verified its update, then
# Steam is stopped and what belongs to this run removed. The station runs it as its own user,
# never the game's, with the client's copy to update at $1; it starts from the current client
# when there is one, or from the bootstrapper of the image's steam package.
#
# Usage: steam-update.sh <client dir>
set -euo pipefail

steam_dir="${1:?the directory of the client}"
export HOME=/tmp/steam-update-home
mkdir -p "$HOME/.local/share"
ln -sfn "$steam_dir" "$HOME/.local/share/Steam"
ln -sfn "$steam_dir" "$HOME/.steam"
# shellcheck disable=SC2174 # one level: /tmp is there
mkdir -m 1777 -p /tmp/.X11-unix
# The user database and machine id live in /tmp (see the Dockerfile); Steam's runtime needs both.
{ cat /etc/passwd.image; echo "station:x:$(id -u):$(id -g)::$HOME:/bin/bash"; } >/tmp/passwd
{ cat /etc/group.image; echo "station:x:$(id -g):"; } >/tmp/group
[ -s /tmp/machine-id ] || dbus-uuidgen >/tmp/machine-id
fail() {
    echo "the Steam client was not updated: $*" >&2
    tail -40 /tmp/steam.log >&2 || true
    echo "--- Xvfb" >&2
    tail -20 /tmp/xvfb.log >&2 || true
    echo "--- Steam console" >&2
    grep -vE "Downloading update|percent complete|status message|GLX" "$steam_dir/logs/console-linux.txt" 2>/dev/null | tail -20 >&2 || true
    exit 1
}

# Without GLX: the steam package pulls in NVIDIA's EGL as the GL provider, and Xvfb crashes
# loading it; the bootstrapper draws nothing that needs GL.
# Steam's runtime talks to a session D-Bus, as a game session has one (session.sh).
dbus-run-session -- xvfb-run -a -e /tmp/xvfb.log -s "-screen 0 1280x800x24 -extension GLX" \
    steam -silent -no-browser >/tmp/steam.log 2>&1 &
runner=$!

# The client is there once Steam has verified its update and re-launched itself in its
# runtime: its web helper starting (or failing to, as it may in a container) comes after.
downloaded() {
    [ -x "$steam_dir/steamrt64/steam" ] && [ -x "$steam_dir/steamrt64/steamwebhelper" ] \
        && grep -q "Verification complete" "$steam_dir/logs/bootstrap_log.txt" 2>/dev/null \
        && grep -q "re-launching steam in SteamRT runtime" "$steam_dir/logs/console-linux.txt" 2>/dev/null
}
ready=0
for _ in $(seq 1 180); do
    if downloaded; then
        ready=1
        break
    fi
    kill -0 "$runner" 2>/dev/null || fail "Steam ended before its client was downloaded"
    sleep 5
done
[ "$ready" = 1 ] || fail "no client after 15 minutes"
echo "the Steam client is downloaded"
sleep 10

steam -shutdown >/dev/null 2>&1 || true
sleep 10
pkill -9 -f "$steam_dir" || true
pkill -9 Xvfb || true
wait "$runner" 2>/dev/null || true

# What belongs to this run, not to the client.
rm -rf "$steam_dir/logs" "$steam_dir/config" "$steam_dir/userdata" "$steam_dir/appcache" \
    "$steam_dir/steamapps" "$steam_dir/.crash" "$steam_dir"/*.pid "$steam_dir/.pixelcloud-updated"
# Steam links parts of the client to itself by the paths of this run (steam -> /client/,
# bin -> ~/.steam/bin32), which point nowhere in a session: the same links, relative.
find "$steam_dir" -maxdepth 1 -type l -lname '/*' -print0 | while IFS= read -r -d '' link; do
    target="$(readlink -f "$link")" || target=""
    rm -f "$link"
    case "$target" in
    "$steam_dir" | "$steam_dir"/*) ln -s "$(realpath -s --relative-to="$steam_dir" "$target")" "$link" ;;
    esac
done
# Steam makes some of its files its user's alone; the game's user copies all of them.
chmod -R a+rX "$steam_dir"
du -sh "$steam_dir"
# The station takes the copy only with this mark.
date -u +%FT%TZ >"$steam_dir/.pixelcloud-updated"
