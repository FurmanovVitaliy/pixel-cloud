#!/usr/bin/env bash
# The steam mode's game: the player's Steam starts the game of the app id from the
# station's library, mounted at its own path, $STEAM_LIBRARY. Steam is the session's copy of the
# station's client, at /opt/steam, and writes and updates itself there as on any PC; the copy goes
# with the session. What Steam keeps of the player (sign-in, settings, userdata) lives in ~/steam and
# travels with their data. Steam stays after the game ends; it is shut down then, and with it
# this script and the session.
#
# Usage: steam-launch.sh <app id>
set -euo pipefail

log() { echo "[steam-launch] $*" >&2; }

app_id="$1"
library="${STEAM_LIBRARY:?the station sets STEAM_LIBRARY}"
steam_dir=/opt/steam
own="$HOME/steam"

if [ ! -x "$steam_dir/steam.sh" ]; then
    log "no Steam client at $steam_dir: the session image is built without one"
    exit 1
fi

# A player directory of the earlier layout kept Steam's files in ~/.local/share/Steam.
if [ ! -d "$own" ] && [ -d "$HOME/.local/share/Steam/config" ]; then
    mkdir -p "$own"
    mv "$HOME/.local/share/Steam/config" "$own/config"
    [ -d "$HOME/.local/share/Steam/userdata" ] && mv "$HOME/.local/share/Steam/userdata" "$own/userdata"
fi
rm -rf "$HOME/.local/share/Steam"

# The player's directories in Steam's; the web helper's cache is not theirs.
mkdir -p "$own/config" "$own/userdata" /tmp/steam-htmlcache
rm -rf "$own/config/htmlcache"
ln -sfn /tmp/steam-htmlcache "$own/config/htmlcache"
ln -sfn "$own/config" "$steam_dir/config"
ln -sfn "$own/userdata" "$steam_dir/userdata"
# Steam's cache of the library's covers and of the apps' and packages' info, ~25 MB that each session
# downloaded again in its first minute, while the player already played: kept in the
# player's directory on this station, out of the copy the hub keeps (saves/archive.go).
mkdir -p "$own/appcache"
rm -rf "$steam_dir/appcache"
ln -sfn "$own/appcache" "$steam_dir/appcache"
# Steam keeps the player's controller settings (the pad's rumble among them) in a library folder
# of its own, not in config: there it was lost with the session's copy of the client.
mkdir -p "$own/controller-configs" "$steam_dir/steamapps/common"
rm -rf "$steam_dir/steamapps/common/Steam Controller Configs"
ln -sfn "$own/controller-configs" "$steam_dir/steamapps/common/Steam Controller Configs"
# The game's Proton prefix is the player's: its Windows user's files hold the saves of a game without
# Steam Cloud and a sign-in such as Microsoft's in its registry. Steam makes it in the session's
# library, which goes with the session; this one travels with the player's data. A game
# with a Linux version leaves it empty.
mkdir -p "$own/compatdata/$app_id" "$library/steamapps/compatdata"
rm -rf "$library/steamapps/compatdata/$app_id"
ln -sfn "$own/compatdata/$app_id" "$library/steamapps/compatdata/$app_id"
# local.vdf holds the sign-in; Steam replaces the file rather than writing into it, so it is a
# copy, brought back while Steam runs. On a station the owner does not trust the station gives no
# sign-in and keeps none: Steam signs out of the player's account at the end, which
# revokes the sign-in, through its CEF remote debugging (steam-signout.py).
rm -f "$steam_dir/.cef-enable-remote-debugging"
if [ "${STEAM_SIGN_OUT:-}" = 1 ]; then
    touch "$steam_dir/.cef-enable-remote-debugging"
fi
[ -f "$own/local.vdf" ] && cp "$own/local.vdf" "$steam_dir/local.vdf"
keep_sign_in() {
    [ "${STEAM_SIGN_OUT:-}" = 1 ] && return 0
    if [ -f "$steam_dir/local.vdf" ] && ! cmp -s "$steam_dir/local.vdf" "$own/local.vdf"; then
        cp "$steam_dir/local.vdf" "$own/local.vdf.tmp" && mv "$own/local.vdf.tmp" "$own/local.vdf"
    fi
}
# sign_out signs Steam out once, where the station asks for it; session.sh calls it too when the
# session is stopped.
sign_out() {
    [ "${STEAM_SIGN_OUT:-}" = 1 ] || return 0
    [ -e /tmp/steam-signed-out ] && return 0
    /opt/pixel-cloud/steam-signout.py "$steam_dir" 10 && touch /tmp/steam-signed-out
}
# shut_down shuts Steam down. Asked to sign out, Steam restarts to its sign-in and may miss the
# first word, whether the sign-out was told or not: it is asked again until the client is gone
# (steamrt64/steam, or ubuntu12_32/steam of an older client).
shut_down() {
    "$steam_dir/steam.sh" -shutdown >/dev/null 2>&1 || true
    [ "${STEAM_SIGN_OUT:-}" = 1 ] || return 0
    for _ in $(seq 1 10); do
        sleep 3
        pgrep -f "^$steam_dir/(steamrt64|ubuntu12_32)/steam( |\$)" >/dev/null || return 0
        "$steam_dir/steam.sh" -shutdown >/dev/null 2>&1 || true
    done
}

# The station's library, and Valve's Proton for a game without a Linux version: Steam installs
# it into the library as it does its runtimes.
/opt/pixel-cloud/steam-config.py "$steam_dir" "$library" "${STEAM_COMPAT_TOOL:-proton_experimental}" "$app_id"

# The Steam Linux Runtime keeps its working files in var/ of its own folder, in the station's
# library, shared with the station owner's Steam: whoever makes var/ first owns it, 0700, and
# every other user's game fails there. Each session keeps its own.
export PRESSURE_VESSEL_VARIABLE_DIR=/tmp/pressure-vessel-var
mkdir -p "$PRESSURE_VESSEL_VARIABLE_DIR"

# Steam logs each change of the app's state: once it has been running and is no longer, the game
# is over, however short it ran, and Steam goes with it.
(
    while sleep 2; do keep_sign_in; done &
    content_log="$steam_dir/logs/content_log.txt"
    until [ -f "$content_log" ]; do sleep 1; done
    tail -n 0 -F "$content_log" 2>/dev/null | while read -r line; do
        case "$line" in
        *"AppID $app_id state changed : "*"App Running"*) running=1 ;;
        *"AppID $app_id state changed : "*)
            if [ "${running:-0}" = 1 ]; then
                log "the game of app $app_id ended, shutting Steam down"
                sign_out || log "Steam did not sign out of the player's account"
                shut_down
                break
            fi
            ;;
        esac
    done
) &

# Switching the account in Steam's power menu signs the player out and closes the game, but
# Steam logs no change of the app's state: it stayed at its sign-in, where anybody could sign in
# to any account on the station. The player's own sign-out ends the session too.
(
    connection_log="$steam_dir/logs/connection_log.txt"
    until [ -f "$connection_log" ]; do sleep 1; done
    tail -n 0 -F "$connection_log" 2>/dev/null | while read -r line; do
        case "$line" in
        *"user initiated logoff"*)
            log "the player signed out of Steam, shutting Steam down"
            shut_down
            break
            ;;
        esac
    done
) &

# Steam's "Switch to Desktop" runs steamos-session-select, which marks that the player leaves.
rm -f /tmp/pixelcloud-leave
(
    until [ -e /tmp/pixelcloud-leave ]; do sleep 1; done
    log "the player switched to the desktop, shutting Steam down"
    shut_down
) &

# Steam's power menu asks logind on the system bus, which the container has none of: asked to
# sleep, Steam darkened its screen for good. The session has a bus of its own, and
# login1.py answers there.
export DBUS_SYSTEM_BUS_ADDRESS=unix:path=/tmp/pixelcloud-system-bus
if dbus-daemon --config-file=/opt/pixel-cloud/system-bus.conf --fork; then
    /opt/pixel-cloud/login1.py "$steam_dir" &
else
    log "no system bus: Steam's power menu does nothing, and its sleep darkens the screen"
fi

log "starting Steam"
# The interface of a Steam Deck: the player has only a gamepad, and only there do Steam's sign-in
# and the dialogs a launch needs (a game's agreement, cloud saves) take one.
# -applaunch on this first command runs while that interface is still creating its stores.
# ShowInterstitials then waits forever: the UI throws
# "Cannot read properties of undefined (reading 'get')" and never answers (Lethal Company).
# The marker below is written when the init after sign-in has finished, so a
# QR sign-in is waited out too, and a second steam.sh only asks the client that is already up.
status=0
"$steam_dir/steam.sh" -gamepadui &
steam_pid=$!
ui_log="$steam_dir/logs/webhelper_js.txt"
log "waiting until Steam's interface has finished signing in"
while ! grep -q "SteamApp Init - After Login total time" "$ui_log" 2>/dev/null; do
    if ! kill -0 "$steam_pid" 2>/dev/null; then
        log "Steam exited before its interface was ready"
        wait "$steam_pid" || status=$?
        keep_sign_in
        exit "$status"
    fi
    sleep 1
done
log "launching app $app_id"
if ! "$steam_dir/steam.sh" -applaunch "$app_id"; then
    log "Steam did not take the launch of app $app_id"
fi
wait "$steam_pid" || status=$?
keep_sign_in
exit "$status"
