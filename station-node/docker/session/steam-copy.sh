#!/usr/bin/env bash
# Gives a steam mode session its own Steam, as the game's user, before the game runs:
# the station's client from /ref to /session/client, and each Steam Linux Runtime the game's
# library has, /library/<name>, to /session/runtime/<name>. The station mounts them at
# /opt/steam and over the library's runtimes: what the session's Steam and runtime write stays
# in the session's copy, which the station removes with the session. A copy is a clone where the
# file system can make one. The directories are the station's: only what is in them is copied.
#
# Usage: steam-copy.sh <runtime name>...
set -euo pipefail

copy() { find "$1" -mindepth 1 -maxdepth 1 "${@:3}" -exec cp -a --reflink=auto -t "$2" {} +; }

copy /ref /session/client
rm -f /session/client/.pixelcloud-updated
for name in "$@"; do
    # Not var/: the runtime's working files of whoever ran it, the owner's Steam among them, 0700
    # and unreadable here; each session keeps its own (steam-launch.sh).
    copy "/library/$name" "/session/runtime/$name" ! -name var
done
# The station starts the session only with this mark.
touch /session/.copied
