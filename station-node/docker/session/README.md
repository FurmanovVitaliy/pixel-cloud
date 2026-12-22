# Play Session Image

One container per play session: headless gamescope, the game, PipeWire, video encoding (H.264/H.265/AV1, VA-API), and audio encoding (Opus). Video bitrate and keyframes are controlled by the station. Two RTP streams leave the container: without networking (`--network none`, the station default) via unix sockets in `RTP_SOCKET_DIR`, otherwise over UDP.

This file is the source of truth for the contract between `station-node` and the session container.

## Build

One image per mode, both targets in a single `Dockerfile` on a shared base:

```sh
docker build --target circle -t pixel-cloud/session:circle-dev station-node/docker/session
docker build --target steam  -t pixel-cloud/session:steam-dev  station-node/docker/session
```

The base is Fedora minimal pinned by digest (`--build-arg FEDORA_IMAGE`), with packages installed only from release repositories without `updates` (`FEDORA_RELEASE`) so rebuilds produce identical layers.

The Proton version for the `circle` image is set with `--build-arg GE_PROTON_VERSION=GE-ProtonX-Y` and `--build-arg GE_PROTON_SHA512=<hash>` from the `.sha512sum` file of that release; a hash mismatch fails the build.

### `steam` mode

The Steam client is not baked into the image. The station keeps it locally and updates it with `steam-update.sh <dir>` (under Xvfb, without signing in, as the station user): it installs the `steam` bootstrap package on first run, then updates Steam; absolute symlinks Steam creates to itself are rewritten to relative ones and files are made world-readable. Before a session, `steam-copy.sh <runtime>...` runs as the game user to copy the client (`/ref`) and the runtimes (`/library/<name>`) into `/session`; the station mounts the client copy at `/opt/steam` and runtimes over the library directories. A runtime comes from the station's own copy of its build (`steam/runtimes/<name>/<buildid>`, made by the station user, closed to the game user's writes, without `var/`), cloned on the station's disk; a runtime Steam is still installing or updating, or one with no copy yet, comes from the library as it is. Once a session has its copies, the station makes the next session's ahead (`steam/sessions/.spare`) from the current client and its runtime copies, and the next session of the same library, client and runtime builds takes that directory whole instead of copying.

Steam runs as on a normal PC: `/opt/steam` is writable (changes live until the container stops), games run through Steam Linux Runtime (pressure-vessel), and Windows games run via Valve Proton. Steam sessions run with a dedicated seccomp profile (`session.steam.seccomp`, default `/etc/pixel-cloud-station/seccomp/steam.json`), with `apparmor` and `systempaths` `unconfined`, without privileges, and on `session.steam.network` (default and only accepted value `pixel-cloud-session`, which reaches the internet but not the station's local network). The station's host Steam library is not mounted: the session gets its own library of the game, mounted writable at the library's host path (`STEAM_LIBRARY`).

`steam-launch.sh`: player-owned Steam files live in `~/steam` and travel with player data: `config` and `userdata` are symlinked from `/opt/steam`, and `local.vdf` (sign-in state) is copied in at start and synced back while Steam runs (Steam replaces this file rather than modifying it in place). The game's Proton prefix (`steamapps/compatdata/<appid>`) in the session library is symlinked to `~/steam/compatdata/<appid>` so non-Steam-Cloud saves and third-party logins persist. The embedded browser cache (`config/htmlcache`) lives in `/tmp`. `steam-config.py` writes the library list (`/opt/steam` and the station library with its `contentid`) and sets `proton_experimental` (`CompatToolMapping`) only for the launched game and only when it has no Linux build in Steam (`appdetails ... platforms`); it removes any global override (`"0"`) so Steam does not download Windows builds over Linux ones. Steam Linux Runtime keeps its variable directory in `var/` of the session's own copy of each runtime and of the client (`steam-copy.sh` leaves `var/` out), in the same mount as the runtime's files, so pressure-vessel builds its container from hard links instead of copying the runtime at each launch. `steam-config.py` disables Steam Input (`UseSteamControllerConfig = "1"`) unless the session has its own `/dev/uinput`. When the uinput proxy is up, the station sets `PIXELCLOUD_STEAM_INPUT=1`: the script clears the previous `"1"` once for that app and preserves the player's choice afterward (tracked in `~/steam/.pixelcloud-steam-input/<appid>`). The session's own system bus carries `networkmanager.py`, which shows Steam (through libnm) the container's network as a wired device with its active connection and IPv4 configuration; without it Steam waits 10 seconds for NetworkManager before it signs in.

`steam.sh -gamepadui` runs in Steam Deck UI mode under `gamescope --steam`: Steam tells gamescope which window to display, and its dialogs (sign-in, EULA, cloud sync) are navigated with a gamepad. `-applaunch <appid>` is sent in a second `steam.sh` call once `logs/webhelper_js.txt` logs `SteamApp Init - After Login total time` (sending `-applaunch` in the first command hits `ShowInterstitials` before UI stores exist and hangs). Before `-applaunch` the script also waits, up to 60 s, until this session's `logs/cloud_log.txt` shows no running cloud sync of the app for two checks in a row: after sign-in Steam evaluates the app's cloud saves and downloads what changed, and a launch in the middle cancels that download, which Steam reports as "Unable to Sync". The script stops Steam once `logs/content_log.txt` shows the game left `App Running`, or once `logs/compat_log.txt` shows the app's last session released (`released, 0 left`) before the game ever ran — a Proton launch adds and releases a secondary session while the game is still starting, which does not count (the player cancelled a launch dialog such as the cloud sync warning or an EULA): the session ends either way.

`entrypoint.sh` provides `/etc/machine-id` from the player's directory (`~/.machine-id`, created on first session), which D-Bus requires in Steam mode.

## Environment variables

Set by `station-node` from its configuration and session parameters.

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `GAME_ID` | yes | — | Game identifier (for session logs) |
| `GAME_EXEC` | yes, except `steam` mode | — | Executable path relative to `/game` |
| `GAME_LAUNCHER` | no | empty | `steam` launches the game via the player's Steam client in `/opt/steam` |
| `STEAM_APP_ID` | when `GAME_LAUNCHER=steam` | — | Steam app ID |
| `STEAM_LIBRARY` | when `GAME_LAUNCHER=steam` | — | Station Steam library mounted at its host path |
| `PIXELCLOUD_STEAM_INPUT` | no | empty | `1` keeps Steam Input enabled when the session has its own `/dev/uinput` |
| `GAME_PLATFORM` | no | by extension | `windows` (Proton) or `linux`; `.exe` implies `windows` |
| `GAME_ARGS` | no | empty | Space-separated game arguments |
| `UMU_GAME_ID` | no | `umu-default` | Game ID for protonfixes, e.g. `umu-1245620` |
| `WIDTH`, `HEIGHT` | no | `1920`, `1080` | Game and stream resolution |
| `FPS` | no | `60` | Frame rate |
| `VIDEO_BITRATE` | no | `5000` | Initial video bitrate in kbps; adjusted dynamically by the station |
| `VIDEO_GOP` | no | `20` | Maximum keyframe interval in frames; the station also requests keyframes on demand |
| `VIDEO_PKT_SIZE` | no | `1400` | Video RTP packet size in bytes |
| `VIDEO_PROFILE` | no | `constrained-baseline` | H.264 profile: `constrained-baseline`, `main`, or `high` (matched in station SDP) |
| `AUDIO_BITRATE` | no | `128000` | Audio bitrate in bps |
| `AUDIO_FRAME_MS` | no | `10` | Opus frame duration in ms |
| `RTP_SOCKET_DIR` | no | empty | Directory with `video.sock` and `audio.sock`; when set, `rtp-relay.py` forwards loopback RTP to the unix sockets and `RTP_HOST` is ignored |
| `RTP_HOST` | no | `127.0.0.1` | UDP destination on the station when `RTP_SOCKET_DIR` is unset |
| `VIDEO_PORT` | no | `5004` | Video UDP port |
| `AUDIO_PORT` | no | `5006` | Audio UDP port |

Stream formats: video — RTP H.264 (PT 96), H.265 (PT 97), or AV1 (PT 98, switched on station command); audio — RTP Opus 48 kHz stereo (PT 111).

## Mounts and devices

| Host source | Container path | Mode | Purpose |
|---|---|---|---|
| Player data directory | `/home/player` | rw | Single Wine/Proton prefix (`prefixes/default`), seeded from `/opt/prefix-template`; saves and `logs/` |
| Game directory | `/game` | ro | Game files |
| `/dev/dri/renderD*` | same path | device | GPU rendering and hardware encoding |
| `/dev/dri/cardN` (same GPU) | same path | device | Required by gamescope alongside the render node |
| `/dev/input/eventN` | same path | device | Station virtual gamepad (in `steam` mode with proxy, mounted over the session `/dev/input`) |
| `/dev/pcuinput-<session>` | `/dev/uinput` | device | `steam` mode with proxy only: per-session uinput device |
| Session socket directory | `/run/pixelcloud` (`= RTP_SOCKET_DIR`) | rw | Used without network; also holds `text.sock` and `video-ctl.sock` |

`station-node` creates the player directory; the container user must have write permission there.

## Unprivileged execution

The container runs as a non-root user and refuses to start as `root`. The station passes:

- `--user <uid>:<gid>` — the game user (`session.game_user`, or the station user);
- `--group-add <gid>` — groups for render/card nodes and input devices;
- `--cap-drop ALL`, `--security-opt no-new-privileges`, `--read-only`, `--tmpfs /tmp`, `--pids-limit` (and `--memory` when configured).

Because the UID is not fixed at build time and D-Bus/Wine require `/etc/passwd` and `/etc/group` entries, those files symlink into `/tmp` and `entrypoint.sh` appends the current `player` UID/GID from `/etc/passwd.image` and `/etc/group.image`. `umask 0007` keeps game files readable by the station via the shared group.

## Logs

`station-node` runs containers with `--rm`, so `docker logs` is unavailable after exit. Diagnostics live in `logs/` inside the player directory: `session.log` (appended per session by `session.sh`, including failing commands and signals), plus `game.log`, `video.log`, `audio.log`, `pipewire*.log`, and `wireplumber.log` (overwritten each session).

Because `station-node` removes the player directory after uploading saves to the hub (and excludes `logs/` from saves), it copies `logs/` to `last-session-logs/` beside the users directory (e.g. `/var/lib/pixel-cloud-station/last-session-logs/`), keeping regular files only (up to 32 files, last 8 MiB each).

## Text input

When `RTP_SOCKET_DIR` is set, `session.sh` starts `text-input.py`, which connects to `$RTP_SOCKET_DIR/text.sock` and types incoming printable ASCII strings (up to 64 characters) into Xwayland gamescope `:0` via XTest (logged to `logs/text-input.log`).

## Encoder control

`video-encoder.py` runs the GStreamer pipeline with an encoder per codec the GPU encodes (`enc-h264`, and `enc-h265`, `enc-av1` where the GPU has them) behind `valve-<codec>` elements, starting on H.264 (H.264 PT 96, H.265 PT 97, AV1 PT 98 via `rtpav1pay`, `vaav1enc` with `gf-group-size=1`). `va-encoders.sh` names those codecs (`gst-inspect-1.0 --exists va<codec>enc`: GStreamer's `va` plugin registers no encoder the driver cannot run, such as `vaav1enc` on AMD GPUs before RDNA 3); `session.sh` builds only their branches, since one unknown element fails the whole pipeline, and ends the session when there is no H.264 encoder. The station runs the same script in the image at its start and offers the browser only those codecs. When `RTP_SOCKET_DIR` is set, `video-encoder.py` listens on `$RTP_SOCKET_DIR/video-ctl.sock` for line commands:

| Command | Action |
|---|---|
| `bitrate <kbps>` | Sets encoder bitrate (100–200000 kbps) and forces a keyframe |
| `keyframe` | Requests an immediate keyframe |
| `codec h264` / `codec h265` / `codec av1` | Switches active encoder starting with a keyframe |
| `fps <n>` | Sets target frame rate (10–240 fps) via `FrameGrid` + `videorate`, starting with a keyframe |

The encoder's exit ends the session. A failed `capture` (`pipewiresrc`) does not: it is stopped and started again against gamescope's node after a pause of 0.1 to 2 s, until it has kept failing for 30 s, while the rest of the pipeline keeps running on the system clock.

Without `RTP_SOCKET_DIR`, bitrate stays at `VIDEO_BITRATE` and keyframes follow `VIDEO_GOP`. The encoder runs with `AMD_DEBUG=lowlatencyenc` and logs UTC millisecond timestamps, rate/fps/codec changes, and keyframe sizes to `logs/video.log`.

## Shutdown

The container exits when the game, either RTP stream, or `rtp-relay.py` exits. In `steam` mode, `steam-launch.sh` stops Steam after the game exits. On stop, `session.sh` gives the remaining processes a 3-second grace period (`STOP_GRACE_SECONDS`); the station's `docker stop` waits `session.stop_timeout` (default 10 s) before killing the container.

## Manual launch

`run-session.sh` starts the container locally with the same parameters `station-node` passes.

The `demo` stage is the guest showcase's image (`media: software`): Xvfb, `x264enc`, Chocolate Doom and
Freedoom, without the GPU stack. `freedoom-launch.sh` starts the game; Chocolate Doom opens a joystick
only by the GUID in its config, and the station's virtual pad carries the ids of the player's own pad,
so `joystick-guid.py` finds the pad's GUID through SDL at every start and the script writes it into
`chocolate-doom.cfg` (`tests/test_freedoom_launch.py`).
