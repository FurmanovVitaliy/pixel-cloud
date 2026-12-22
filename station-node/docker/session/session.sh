#!/usr/bin/env bash
# Runs as the session user: media stack, game inside headless gamescope, RTP streams.
# The session ends, and the container stops, as soon as the game or a stream exits.
set -euo pipefail

log() { echo "[session] $*" >&2; }

# The container is removed when it exits (docker run --rm), and its output with it: the
# messages of this script are kept in the user directory as well, one block per session.
mkdir -p "$HOME/logs"
exec 2> >(tee -a "$HOME/logs/session.log" >&2)
log "session starting at $(date -Is), game ${GAME_ID:-?}"
# set -e ends the session silently on a failing command; name it.
trap 'log "failed with status $? at line $LINENO: $BASH_COMMAND"' ERR

require() {
    if [ -z "${!1:-}" ]; then
        log "required variable $1 is not set"
        exit 1
    fi
}

require GAME_ID
# The steam mode runs the game through the player's Steam client by its app id;
# otherwise the game is an executable in /game.
GAME_LAUNCHER="${GAME_LAUNCHER:-}"
if [ "$GAME_LAUNCHER" = "steam" ]; then
    require STEAM_APP_ID
else
    require GAME_EXEC
fi

GAME_DIR="/game"
GAME_PLATFORM="${GAME_PLATFORM:-}"
GAME_ARGS="${GAME_ARGS:-}"

WIDTH="${WIDTH:-1920}"
HEIGHT="${HEIGHT:-1080}"
FPS="${FPS:-60}"
# gamescope composites this often, twice the stream's rate: a game frame waits for the next
# composite up to 8 ms, not 16, and videorate keeps the first composite of each stream frame
# without holding it back.
CAPTURE_HZ="${CAPTURE_HZ:-$((FPS * 2))}"
VIDEO_BITRATE="${VIDEO_BITRATE:-5000}" # kbit/s
VIDEO_GOP="${VIDEO_GOP:-20}"
# vah265enc and vaav1enc take up to 32768 frames (the image's patches), vah264enc up to 1024.
VIDEO_GOP_H264=$((VIDEO_GOP < 1024 ? VIDEO_GOP : 1024))
VIDEO_GOP_AV1=$((VIDEO_GOP < 32768 ? VIDEO_GOP : 32768))
VIDEO_PKT_SIZE="${VIDEO_PKT_SIZE:-1400}"
VIDEO_PROFILE="${VIDEO_PROFILE:-constrained-baseline}"
MEDIA_DRIVER="${MEDIA_DRIVER:-vaapi}"
AUDIO_BITRATE="${AUDIO_BITRATE:-128000}" # bit/s
AUDIO_FRAME_MS="${AUDIO_FRAME_MS:-10}"
RTP_HOST="${RTP_HOST:-127.0.0.1}"
VIDEO_PORT="${VIDEO_PORT:-5004}"
AUDIO_PORT="${AUDIO_PORT:-5006}"
# Without network the streams go to the container's own loopback, and rtp-relay.py hands
# them to the station through the sockets in this directory.
RTP_SOCKET_DIR="${RTP_SOCKET_DIR:-}"
if [ -n "$RTP_SOCKET_DIR" ]; then
    RTP_HOST="127.0.0.1"
fi

AUDIO_SINK="session"
game_path="$GAME_DIR/${GAME_EXEC:-}"

if [ "$GAME_LAUNCHER" = "steam" ]; then
    GAME_PLATFORM="steam"
elif [ ! -f "$game_path" ]; then
    log "game executable not found: $game_path"
    exit 1
fi
if [ -z "$GAME_PLATFORM" ]; then
    case "${GAME_EXEC,,}" in
        *.exe) GAME_PLATFORM="windows" ;;
        *) GAME_PLATFORM="linux" ;;
    esac
fi

STOP_GRACE_SECONDS=3

pids=()
cleanup() {
    trap - EXIT TERM INT
    # A station the owner does not trust signs Steam out of the player's account before it goes, unless the end of the game did already.
    if [ "$GAME_PLATFORM" = "steam" ] && [ "${STEAM_SIGN_OUT:-}" = 1 ] && [ ! -e /tmp/steam-signed-out ]; then
        /opt/pixel-cloud/steam-signout.py /opt/steam 5 && touch /tmp/steam-signed-out
    fi
    for pid in "${pids[@]}"; do
        kill "$pid" 2>/dev/null || true
    done
    # Wine processes can ignore the request for a long time. This script is PID 1, so
    # leaving after a short grace period makes the kernel kill whatever is still alive.
    for _ in $(seq 1 $((STOP_GRACE_SECONDS * 10))); do
        [ -z "$(jobs -rp)" ] && break
        sleep 0.1
    done
}
trap cleanup EXIT
trap 'log "stopped by signal"; exit 143' TERM INT

mkdir -p "$HOME/logs"

# --- media stack ---------------------------------------------------------------
eval "$(dbus-launch --sh-syntax)"
pids+=("$DBUS_SESSION_BUS_PID")

pipewire >"$HOME/logs/pipewire.log" 2>&1 &
pids+=($!)
wireplumber >"$HOME/logs/wireplumber.log" 2>&1 &
pids+=($!)
pipewire-pulse >"$HOME/logs/pipewire-pulse.log" 2>&1 &
pids+=($!)

for _ in $(seq 1 50); do
    pactl info >/dev/null 2>&1 && break
    sleep 0.2
done
if ! pactl info >/dev/null 2>&1; then
    log "sound server did not start"
    exit 1
fi
# The defaults are wireplumber's to keep: until it is up, the sound server answers "Not
# supported", so they are asked for again for a while.
set_default() {
    for _ in $(seq 1 50); do
        pactl "$1" "$2" 2>/dev/null && return 0
        sleep 0.2
    done
    pactl "$1" "$2"
}
pactl load-module module-null-sink sink_name="$AUDIO_SINK" >/dev/null
set_default set-default-sink "$AUDIO_SINK"
# The microphone: the player's, from the station's socket, decoded into a FIFO the source reads;
# without the socket, or a pipewire-pulse without module-pipe-source, a
# silent one: a game that lists the microphones for its voice chat may crash on finding none
# (Project Zomboid's FMOD).
mic_fifo=/tmp/microphone.fifo
mic_from_player=0
if [ -n "${RTP_SOCKET_DIR:-}" ] && mkfifo "$mic_fifo" 2>/dev/null \
    && pactl load-module module-pipe-source source_name=microphone file="$mic_fifo" \
        format=s16le rate=48000 channels=1 >/dev/null 2>&1; then
    mic_from_player=1
else
    pactl load-module module-null-sink sink_name=microphone media.class=Audio/Source/Virtual >/dev/null
fi
set_default set-default-source microphone

# --- game ----------------------------------------------------------------------
case "$GAME_PLATFORM" in
    windows)
        # Saves live in the prefix. All the player's games share one, as in PortProton: its
        # system part (~270 MB) is stored and copied to the hub once per player, not per game. Proton is called directly: umu-run insists on the Steam Runtime container,
        # and that one cannot create its namespaces inside Docker.
        export STEAM_COMPAT_DATA_PATH="$HOME/prefixes/default"
        # The player's copy leaves out what is the same as the image's template:
        # bring it back, never over what the player's games changed. The list of the
        # template's files tells the station what to leave out next time.
        mkdir -p "$STEAM_COMPAT_DATA_PATH"
        cp -dR --preserve=mode,timestamps --update=none /opt/prefix-template/. "$STEAM_COMPAT_DATA_PATH/"
        cp /opt/prefix-template.sha256 "$HOME/.pixelcloud-prefix-template"
        export STEAM_COMPAT_CLIENT_INSTALL_PATH="$HOME/.steam"
        export UMU_ID="${UMU_GAME_ID:-umu-default}"
        export SteamAppId="${UMU_ID#umu-}" SteamGameId="${UMU_ID#umu-}"
        mkdir -p "$STEAM_COMPAT_DATA_PATH" "$STEAM_COMPAT_CLIENT_INSTALL_PATH"
        game_cmd=("$PROTONPATH/proton" run "$game_path")
        ;;
    linux)
        game_cmd=("$game_path")
        ;;
    steam)
        # Steam, under the player's own account, starts the game and checks its license;
        # the player signs in through Steam's window in the stream the first time.
        game_cmd=(/opt/pixel-cloud/steam-launch.sh "$STEAM_APP_ID")
        ;;
    *)
        log "unsupported GAME_PLATFORM: $GAME_PLATFORM"
        exit 1
        ;;
esac
if [ -n "$GAME_ARGS" ]; then
    # shellcheck disable=SC2206 # arguments are split on spaces on purpose
    game_cmd+=($GAME_ARGS)
fi

log "starting $GAME_PLATFORM game: ${game_cmd[*]}"
if [ "$GAME_PLATFORM" != "steam" ]; then
    cd "$(dirname "$game_path")"
fi
xvfb_pid=""
node=""
if [ "$MEDIA_DRIVER" = "software" ]; then
    Xvfb :0 -screen 0 "${WIDTH}x${HEIGHT}x24" -nolisten tcp -noreset >"$HOME/logs/xvfb.log" 2>&1 &
    xvfb_pid=$!
    pids+=("$xvfb_pid")
    for _ in $(seq 1 50); do
        [ -S /tmp/.X11-unix/X0 ] && break
        kill -0 "$xvfb_pid" 2>/dev/null || break
        sleep 0.1
    done
    if [ ! -S /tmp/.X11-unix/X0 ]; then
        log "Xvfb display :0 did not appear, see logs/xvfb.log"
        exit 1
    fi
    DISPLAY=:0 SDL_VIDEODRIVER=x11 SDL_AUDIODRIVER=pulseaudio SDL_RENDER_DRIVER=software \
        "${game_cmd[@]}" >"$HOME/logs/game.log" 2>&1 &
    gamescope_pid=$!
    pids+=("$gamescope_pid")
else
    # Steam's own integration with gamescope, as on a Steam Deck: Steam tells gamescope which of its
    # windows to show and takes the gamepad in its dialogs.
    gamescope_steam=()
    if [ "$GAME_PLATFORM" = "steam" ]; then
        gamescope_steam=(--steam)
    fi
    gamescope --backend headless -W "$WIDTH" -H "$HEIGHT" -w "$WIDTH" -h "$HEIGHT" -r "$CAPTURE_HZ" "${gamescope_steam[@]}" \
        -- "${game_cmd[@]}" >"$HOME/logs/game.log" 2>&1 &
    gamescope_pid=$!
    pids+=("$gamescope_pid")

    for _ in $(seq 1 100); do
        node="$(pw-dump | jq -r '.[] | select(.type == "PipeWire:Interface:Node")
            | select(.info.props."node.name" == "gamescope") | .id' | head -n 1)"
        [ -n "$node" ] && break
        kill -0 "$gamescope_pid" 2>/dev/null || break
        sleep 0.2
    done
    if [ -z "$node" ]; then
        log "gamescope video node did not appear, see logs/game.log"
        exit 1
    fi
fi

# --- streams -------------------------------------------------------------------
relays=()
if [ -n "$RTP_SOCKET_DIR" ]; then
    /opt/pixel-cloud/rtp-relay.py "$VIDEO_PORT" "$RTP_SOCKET_DIR/video.sock" >"$HOME/logs/relay-video.log" 2>&1 &
    pids+=($!)
    relays+=($!)
    /opt/pixel-cloud/rtp-relay.py "$AUDIO_PORT" "$RTP_SOCKET_DIR/audio.sock" >"$HOME/logs/relay-audio.log" 2>&1 &
    pids+=($!)
    relays+=($!)
fi
gst-launch-1.0 -q pulsesrc device="$AUDIO_SINK.monitor" \
    ! audioconvert ! audioresample ! 'audio/x-raw,rate=48000,channels=2' \
    ! opusenc bitrate="$AUDIO_BITRATE" frame-size="$AUDIO_FRAME_MS" audio-type=restricted-lowdelay \
    ! rtpopuspay pt=111 \
    ! udpsink host="$RTP_HOST" port="$AUDIO_PORT" sync=false >"$HOME/logs/audio.log" 2>&1 &
audio_pid=$!
pids+=("$audio_pid")

# va_branches sets h265 and av1 to the pipeline's branches of those encoders the GPU has, named in
# $1 as va-encoders.sh prints them: an encoder it has not is no branch.
va_branches() {
    h265=() av1=()
    if [[ ",$1," == *,h265,* ]]; then
        h265=(frames. ! valve name=valve-h265 drop=true
            ! vapostproc ! 'video/x-raw(memory:VAMemory),format=NV12' ! queue max-size-buffers=3
            ! vah265enc name=enc-h265 key-int-max="$VIDEO_GOP" b-frames=0
            ! 'video/x-h265,profile=main'
            ! h265parse ! rtph265pay name=pay-h265 config-interval=-1 mtu="$VIDEO_PKT_SIZE" pt=97 ! rtp.)
    fi
    if [[ ",$1," == *,av1,* ]]; then
        av1=(frames. ! valve name=valve-av1 drop=true
            ! vapostproc ! 'video/x-raw(memory:VAMemory),format=NV12' ! queue max-size-buffers=3
            ! vaav1enc name=enc-av1 key-int-max="$VIDEO_GOP_AV1" gf-group-size=1 rate-control=cbr target-usage=1
            ! av1parse ! 'video/x-av1,stream-format=obu-stream,alignment=tu'
            ! rtpav1pay name=pay-av1 mtu="$VIDEO_PKT_SIZE" pt=98 ! rtp.)
    fi
}

# gamescope's node gives NV12 without a frame rate. The encoder is told the rate, or it
# spends the bitrate as for half the frames; the queues let the capture take the next frame
# while the GPU encodes, or gamescope runs out of buffers and drops frames.
# video-encoder.py is gst-launch-1.0 that takes the station's commands for the encoder "enc"
# and starts it at VIDEO_BITRATE. AMD's encoder otherwise slows its clock down
# between frames: 13 ms a frame against 6 in its low-latency mode.
video_control=""
if [ -n "$RTP_SOCKET_DIR" ]; then
    video_control="$RTP_SOCKET_DIR/video-ctl.sock"
fi
# Each frame goes to one encoder: H.264, which every browser takes, until the station says the
# player's browser takes H.265 or, the TV app, AV1. The other encoders get
# nothing and cost nothing. vaav1enc holds gf-group-size - 1 frames back: one, no golden frame
# group, holds none.
# vaav1enc at target-usage=1: on AMD's VCN the fastest, not the default 4 (2560x1440, 1800 frames:
# 3.9 ms a frame against 8.9 at 4 and 15.7 at 7; vah265enc 3.4-3.5 at any). At 4 it took ~15 ms
# a frame at 1440p under a game, and the capture starved behind it.
# Each has its own upload to the GPU: an encoder keeps the last frames it took, and from a
# shared pool that starved the other one for seconds after a switch.
# pipewiresrc copies each frame out of gamescope's buffer (always-copy): vapostproc took 2560x1440
# straight from PipeWire's memory in 10-14 ms a frame against 5 from a copy of it; at 1920x1080
# both are 3-4 ms.
# The queue after it drops its oldest frame rather than wait: an encoder behind, as vaav1enc at
# 2560x1440 under a heavy game, otherwise stops pipewiresrc taking gamescope's frames, gamescope
# runs out of buffers and the capture fails. A lost frame is better than a lost session.
if [ "$MEDIA_DRIVER" = "software" ]; then
    # shellcheck disable=SC2097,SC2098 # the same values, put in the encoder's environment as well
    VIDEO_BITRATE="$VIDEO_BITRATE" FPS="$FPS" /opt/pixel-cloud/video-encoder.py "$video_control" h264 \
        ximagesrc name=capture display-name=:0 use-damage=false show-pointer=false do-timestamp=true \
        ! "video/x-raw,framerate=$FPS/1" \
        ! queue max-size-buffers=3 \
        ! videorate name=rate drop-only=true ! capsfilter name=fps caps="video/x-raw,framerate=$FPS/1" \
        ! tee name=frames \
        frames. ! valve name=valve-h264 drop=false \
        ! videoconvert ! video/x-raw,format=I420 ! queue max-size-buffers=3 \
        ! x264enc name=enc-h264 tune=zerolatency speed-preset=ultrafast threads=1 bframes=0 key-int-max="$VIDEO_GOP_H264" \
        ! "video/x-h264,profile=$VIDEO_PROFILE" \
        ! h264parse ! rtph264pay name=pay-h264 config-interval=-1 mtu="$VIDEO_PKT_SIZE" pt=96 ! rtp. \
        funnel name=rtp ! udpsink host="$RTP_HOST" port="$VIDEO_PORT" sync=false >"$HOME/logs/video.log" 2>&1 &
else
    # Only the encoders the GPU has (va-encoders.sh): the pipeline is parsed whole, and one element
    # it does not know fails it, the stream in every codec with it. The station offers the
    # browser the same codecs, found by the same script.
    encoders=$(/opt/pixel-cloud/va-encoders.sh)
    log "the GPU encodes: ${encoders:-nothing}"
    if [[ ",$encoders," != *,h264,* ]]; then
        log "the GPU has no H.264 encoder (VA-API): the session cannot stream"
        exit 1
    fi
    va_branches "$encoders"
    # shellcheck disable=SC2097,SC2098 # the same values, put in the encoder's environment as well
    VIDEO_BITRATE="$VIDEO_BITRATE" FPS="$FPS" AMD_DEBUG=lowlatencyenc /opt/pixel-cloud/video-encoder.py "$video_control" "$encoders" \
        pipewiresrc name=capture path="$node" do-timestamp=true always-copy=true \
        ! queue max-size-buffers=3 leaky=downstream \
        ! videorate name=rate drop-only=true ! capsfilter name=fps caps="video/x-raw,framerate=$FPS/1" \
        ! tee name=frames \
        frames. ! valve name=valve-h264 drop=false \
        ! vapostproc ! 'video/x-raw(memory:VAMemory),format=NV12' ! queue max-size-buffers=3 \
        ! vah264enc name=enc-h264 key-int-max="$VIDEO_GOP_H264" \
        ! "video/x-h264,profile=$VIDEO_PROFILE" \
        ! h264parse ! rtph264pay name=pay-h264 config-interval=-1 mtu="$VIDEO_PKT_SIZE" pt=96 ! rtp. \
        "${h265[@]}" "${av1[@]}" \
        funnel name=rtp ! udpsink host="$RTP_HOST" port="$VIDEO_PORT" sync=false >"$HOME/logs/video.log" 2>&1 &
fi
video_pid=$!
pids+=("$video_pid")

if [ -n "$RTP_SOCKET_DIR" ]; then
    # Text the player types without a keyboard goes into gamescope's Xwayland. Its
    # end does not end the session.
    /opt/pixel-cloud/text-input.py "$RTP_SOCKET_DIR/text.sock" ":0" >"$HOME/logs/text-input.log" 2>&1 &
    pids+=($!)
    # The player's microphone, when they turn it on; its end does not end the session either.
    if [ "$mic_from_player" = 1 ]; then
        (/opt/pixel-cloud/mic-relay.py "$RTP_SOCKET_DIR/mic.sock" \
            | gst-launch-1.0 -q fdsrc fd=0 do-timestamp=true \
                ! 'application/x-rtp-stream,media=audio,clock-rate=48000,encoding-name=OPUS' \
                ! rtpstreamdepay ! rtpopusdepay ! opusdec plc=true \
                ! audioconvert ! audioresample ! 'audio/x-raw,format=S16LE,rate=48000,channels=1' \
                ! filesink location="$mic_fifo" sync=false) >"$HOME/logs/mic.log" 2>&1 &
        pids+=($!)
    fi
    log "streaming video and audio through the sockets in $RTP_SOCKET_DIR"
else
    log "streaming video to $RTP_HOST:$VIDEO_PORT and audio to $RTP_HOST:$AUDIO_PORT"
fi

# The game, a stream or a relay ending means the session is over.
wait_pids=("$gamescope_pid" "$audio_pid" "$video_pid" "${relays[@]}")
if [ -n "$xvfb_pid" ]; then
    wait_pids+=("$xvfb_pid")
fi
wait -n "${wait_pids[@]}" || true
log "session finished"
