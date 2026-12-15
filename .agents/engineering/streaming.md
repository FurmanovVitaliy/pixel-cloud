# Streaming pipeline and bitrate control

> Purpose: explain how PixelCloud captures, encodes, transports, and adapts game video, audio, and input over WebRTC.
> Scope: `station-node/docker/session/video-encoder.py`, `station-node/pkg/wrtc/`, `station-node/internal/domain/sessions/video_control.go`, and `frontend/src/play/bitrate.ts`. Raw benchmark journals stay private.
> Status: CURRENT
> Verified against: `f20ac04` (2026-12-11)
> Primary code paths:
>   - `station-node/docker/session/video-encoder.py`
>   - `station-node/internal/domain/sessions/video_control.go`
>   - `station-node/pkg/wrtc/**`
>   - `frontend/src/play/bitrate.ts`
> Related docs:
>   - `../services/station-node.md`
>   - `../services/frontend.md`
>   - `../flows/webrtc-signaling.md`
> Update triggers:
>   - changes to `video-encoder.py`, `pkg/wrtc/`, `video_control.go`, or `bitrate.ts`

## Overview

PixelCloud streams games from a Docker session container on the station to the player's browser or Android TV app with minimal buffering. The pipeline separates **capture and hardware encoding** inside the session container from **WebRTC transport, packet recovery, and bitrate steering** in `station-node` and the client.

## Media pipeline

```mermaid
flowchart LR
  game[Game / Proton / Wine] --> pw["pipewiresrc (capture)"]
  pw --> rate["videorate + fps capsfilter"]
  rate --> valve["valve-<codec>"]
  valve --> enc["VA-API encoder (vah264enc / vah265enc / vaav1enc)"]
  enc --> rtp["RTP payloader -> Unix socket"]
  rtp --> wrtc["station-node pkg/wrtc (FlexFEC-03, NACK/RTX, playout-delay)"]
  wrtc -- "WebRTC SRTP (direct or coturn)" --> client[Browser / tv-native]
  client -- "WebRTC DataChannel (input, latency, bitrate ask)" --> wrtc
  wrtc -- "video-ctl.sock" --> enc
```

### Session container encoder (`video-encoder.py`)

- `video-encoder.py` runs GStreamer with `pipewiresrc` (`capture`), `videorate` (`rate`), and a `fps` capsfilter feeding per-codec valves (`valve-<codec>`) and VA-API encoders (`vah264enc`, `vah265enc`, `vaav1enc`).
- **Live steering (`video-ctl.sock`):** `station-node` connects to the encoder over a Unix domain socket and sends line commands without restarting the pipeline:
  - `bitrate <kbit/s>` — updates encoder bitrate (and `vah265enc` `min-qp`; `vah264enc` starts a new GOP with a keyframe).
  - `keyframe` — forces the next frame to be a keyframe.
  - `codec <name>` — switches the active `valve-<codec>` on a keyframe.
  - `fps <n>` — adjusts the `fps` capsfilter within the session's configured ceiling.
- **Clients ask for H.265:** the station takes the first codec of the client's answer; the browser and the TV app (`PLAY_CODEC`) put H.265 first. With `vaav1enc` at 2560×1440, gamescope's PipeWire stream ran out of buffers under Stalker 2 and the capture failed within 1–12 minutes; with `vah265enc` the same game ran 34 minutes without a capture error.
- **The capture never waits:** the queue right after `pipewiresrc` is `leaky=downstream`. An encoder that falls behind loses frames instead of blocking `pipewiresrc`, which would stop taking gamescope's frames until gamescope's PipeWire stream ran out of buffers and the capture failed.
- **Capture failures:** an error of the `capture` element restarts only that element (NULL → PLAYING, reconnecting to gamescope's PipeWire node) after a pause that grows from 0.1 to 2 s, until it has kept failing for 30 s (a start that lasted 5 s begins the count again); its EOS is held back so the encoders and the sink keep running. Any other pipeline error, or a capture that keeps failing, ends the encoder and with it the session (`session.sh` waits on it). The pipeline runs on the system clock: the clock `pipewiresrc` provides stops with the capture, and a restarted capture would then stamp every frame with the same time.

### Station WebRTC peer (`station-node/pkg/wrtc/`)

- **DTLS identity:** uses the station's persistent DTLS certificate, whose fingerprint is verified by the client against the owner-signed `StationCert`.
- **Playout-delay extension (`playout.go`):** attaches the `playout-delay` RTP header extension (`http://www.webrtc.org/experiments/rtp-hdrext/playout-delay`) so libwebrtc-based browsers (including WebKit) bound their jitter buffer in `fast` mode (up to `500 ms` max) or `smooth` mode (`0..10 s`).
- **Packet recovery (`fec.go`, `resends.go`):** supports FlexFEC-03 (payload type `118`) configured ahead of NACK/TWCC interceptors, plus RTX/NACK retransmissions.

## Bitrate and frame-rate control

PixelCloud uses a single **frame-delay-driven** bitrate controller (`frontend/src/play/bitrate.ts`) paired with server-side bounds (`station-node/internal/domain/sessions/video_control.go`):

1. **Detecting congestion before packet loss (`bitrate.ts`):**
   - Tracks frame arrival delay relative to the best recent baseline (`queueMs: 30 ms`, `midQueueMs: 60 ms`, `deepQueueMs: 100 ms`), falling back to RTT rise (`queueRtts: 3`, `rttRiseMs: 150`) when frame timing is unavailable.
   - Cuts bitrate proportionally (`down: 0.9`, `midDown: 0.8`, `deepDown: 0.7`, or `drainMs: 2000` drain target under deep queues) before bufferbloat causes packet loss and freezes.
   - Ignores post-stall keyframe bursts (`stallShare: 0.1`) so a loading screen pause does not trigger unnecessary bitrate drops.
   - Caps bitrate under `coturn` relay (`relayMost: 18_000 kbit/s` to stay under coturn's `max-bps=2500000` / `20 Mbit/s` limit) and direct paths (`most: 25_000 kbit/s`).
2. **Station enforcement (`video_control.go`):**
   - `station-node` treats browser requests as untrusted hints: it clamps requested bitrates to `[min, max]`, rate-limits changes to `bitrateInterval` (`500 ms`), and halves FPS when the requested bitrate falls below the station's floor (`3_000 kbit/s`).

## Invariants

- The client never bypasses the station's configured `[min, max]` bitrate or maximum FPS.
- `StationCert` DTLS fingerprint verification runs before media/input channels are trusted.

## Code map

- `station-node/docker/session/video-encoder.py` — live-steered GStreamer VA-API pipeline
- `station-node/internal/domain/sessions/video_control.go` — `videoControl`, `setBitrate`, `encoderConnected`
- `station-node/pkg/wrtc/` — `peer.go`, `fec.go`, `playout.go`, `resends.go`, `keyframes.go`
- `frontend/src/play/bitrate.ts` — `BITRATE` controller
