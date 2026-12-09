#!/usr/bin/env bash
# Starts a session container by hand, the way station-node is meant to start it.
# Usage: USERS_DIR=... ./run-session.sh <username> <game dir> <executable> [game id]
# Every variable from README.md can be overridden through the environment.
set -euo pipefail

if [ "$#" -lt 3 ]; then
    echo "usage: $0 <username> <game dir> <executable> [game id]" >&2
    exit 1
fi

username="$1"
game_dir="$(realpath "$2")"
game_exec="$3"
game_id="${4:-$(basename "$game_dir" | tr '[:upper:] ' '[:lower:]-')}"

IMAGE="${IMAGE:-pixel-cloud/session:dev}"
USERS_DIR="${USERS_DIR:-$HOME/.local/share/pixel-cloud/users}"
RENDER_NODE="${RENDER_NODE:-/dev/dri/renderD128}"
INPUT_DEVICE="${INPUT_DEVICE:-}"

# gamescope refuses a GPU without its primary node, so the card of the same GPU goes in too.
CARD_NODE="${CARD_NODE:-}"
if [ -z "$CARD_NODE" ]; then
    card="$(basename "$(ls -d "/sys/class/drm/$(basename "$RENDER_NODE")/device/drm/card"* | head -n 1)")"
    CARD_NODE="/dev/dri/$card"
fi

user_dir="$USERS_DIR/$username"
mkdir -p "$user_dir"

args=(
    --rm --name "pixel-cloud-session-$username"
    --network host
    --user "$(id -u):$(id -g)"
    --cap-drop ALL --security-opt no-new-privileges --read-only --tmpfs /tmp
    --device "$RENDER_NODE" --device "$CARD_NODE"
    --group-add "$(stat -c %g "$RENDER_NODE")" --group-add "$(stat -c %g "$CARD_NODE")"
    -v "$user_dir:/home/player"
    -v "$game_dir:/game:ro"
    -e GAME_ID="$game_id" -e GAME_EXEC="$game_exec"
)
if [ -n "$INPUT_DEVICE" ]; then
    args+=(--device "$INPUT_DEVICE" --group-add "$(stat -c %g "$INPUT_DEVICE")")
fi
for name in GAME_PLATFORM GAME_ARGS UMU_GAME_ID WIDTH HEIGHT FPS VIDEO_BITRATE VIDEO_GOP \
    VIDEO_PKT_SIZE AUDIO_BITRATE AUDIO_FRAME_MS RTP_HOST VIDEO_PORT AUDIO_PORT; do
    if [ -n "${!name:-}" ]; then
        args+=(-e "$name=${!name}")
    fi
done

exec docker run "${args[@]}" "$IMAGE"
