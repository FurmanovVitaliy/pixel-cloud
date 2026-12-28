# Streaming pipeline and bitrate control

> Purpose: explain how PixelCloud captures, encodes, transports, and adapts game video, audio, and input over WebRTC.
> Scope: `station-node/docker/session/video-encoder.py`, `station-node/pkg/wrtc/`, `station-node/internal/domain/sessions/video_control.go`, and `frontend/src/features/play/rate/bitrate.ts`. Raw benchmark journals stay private.
> Status: CURRENT
> Verified against: `5b7ecd8` (station brake), `b35862c` (AV1), `22d6120` (key frame on a clear path) (2026-12-20), `795084c` (codecs the GPU encodes) (2026-12-22)
> Primary code paths:
>   - `station-node/docker/session/video-encoder.py`
>   - `station-node/internal/domain/sessions/video_control.go`
>   - `station-node/pkg/wrtc/**`
>   - `frontend/src/features/play/rate/bitrate.ts`
> Related docs:
>   - `../decisions/ADR-0009-station-brake-two-loops.md`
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
  wrtc -- "DataChannel: brake" --> client
  wrtc -- "video-ctl.sock" --> enc
```

### Session container encoder (`video-encoder.py`)

- `video-encoder.py` runs GStreamer with `pipewiresrc` (`capture`), `videorate` (`rate`), and a `fps` capsfilter feeding per-codec valves (`valve-<codec>`) and VA-API encoders (`vah264enc`, `vah265enc`, `vaav1enc`).
- **Live steering (`video-ctl.sock`):** `station-node` connects to the encoder over a Unix domain socket and sends line commands without restarting the pipeline:
  - `bitrate <kbit/s>` — updates encoder bitrate (and `vah265enc` `min-qp`; `vah264enc` starts a new GOP with a keyframe).
  - `keyframe` — forces the next frame to be a keyframe.
  - `codec <name>` — switches the active `valve-<codec>` on a keyframe.
  - `fps <n>` — adjusts the `fps` capsfilter within the session's configured ceiling; `vah265enc` and `vaav1enc` take a new rate at or below the one they opened at from the next frame, without a key frame (the image's `gst-va-h265-live-bitrate.patch`, `gst-va-av1-live-framerate.patch`).
- **Codec choice:** the station offers H.265, H.264 and last AV1, and takes AV1 only when the client's answer puts it first, else H.265 when the answer has it, else H.264. The browser (`frontend/src/features/play/session/codec.ts`) asks `MediaCapabilities` once whether the device decodes the station's largest stream (1440p, 120 fps, 25 Mbit/s) in AV1 smoothly and power-efficiently, and then puts AV1 first; otherwise it keeps the station's order. The TV app (`PLAY_CODEC`) asks for H.265. `?codec=av1|h265|h264` asks for one on any device. A connection in AV1 that decodes nothing falls back to the station's order for the rest of the page.
- **Codecs the GPU encodes:** the offer goes out before the session's container starts (the container starts on the player's keys, which arrive over the stream), so at its start the station runs the session image's `va-encoders.sh` once — a locked container on the render node, no network, `docker run --pull never` — and drops H.265 or AV1 from every later offer when the GPU has no encoder for it (AV1 on AMD GPUs before RDNA 3). `session.sh` builds only the same encoders. Until a check succeeds (retried each minute) the station offers what the config allows, and the owner panel shows the failure; a GPU without H.264 encoding is reported there as unable to stream. The codecs found are reported among the station's versions (`encoders`).
- **AV1 encoder settings:** `vaav1enc` runs at `target-usage=1`, the fastest on AMD VCN. At 2560×1440 it took `3.9 ms` a frame against `8.9 ms` at the default `4` (and `15.7 ms` at `7`); `vah265enc` takes `3.4–3.5 ms`. At `4`, under a game at 1440p, it fell behind the capture, and gamescope's PipeWire stream ran out of buffers. Its GOP may be up to `32768` frames, as `vah265enc`'s (`gst-va-av1-gop.patch`; upstream caps it at `1024`, a key frame every 17 s at 60 fps).
- **AV1 on the bench** (paired, 8 Mbit/s asked, Big Buck Bunny): VMAF `96 → 99.2–99.8`, 5th percentile `84–87 → 97.7–99.5`, at `8.9 → 5.8 Mbit/s` sent; encode time on par. AV1 frames arrive slightly less evenly (spread p95 `+2–3 ms`).
- **The capture never waits:** the queue right after `pipewiresrc` is `leaky=downstream`. An encoder that falls behind loses frames instead of blocking `pipewiresrc`, which would stop taking gamescope's frames until gamescope's PipeWire stream ran out of buffers and the capture failed.
- **Capture failures:** an error of the `capture` element restarts only that element (NULL → PLAYING, reconnecting to gamescope's PipeWire node) after a pause that grows from 0.1 to 2 s, until it has kept failing for 30 s (a start that lasted 5 s begins the count again); its EOS is held back so the encoders and the sink keep running. Any other pipeline error, or a capture that keeps failing, ends the encoder and with it the session (`session.sh` waits on it). The pipeline runs on the system clock: the clock `pipewiresrc` provides stops with the capture, and a restarted capture would then stamp every frame with the same time.

### Station WebRTC peer (`station-node/pkg/wrtc/`)

- **DTLS identity:** uses the station's persistent DTLS certificate, whose fingerprint is verified by the client against the owner-signed `StationCert`.
- **Playout-delay extension (`playout.go`):** attaches the `playout-delay` RTP header extension (`http://www.webrtc.org/experiments/rtp-hdrext/playout-delay`) so libwebrtc-based browsers (including WebKit) bound their jitter buffer in `fast` mode (up to `500 ms` max) or `smooth` mode (`0..10 s`).
- **Packet recovery (`fec.go`, `resends.go`):** supports FlexFEC-03 (payload type `118`) configured ahead of NACK/TWCC interceptors, plus RTX/NACK retransmissions. Resends are budgeted: none older than `resendMaxAge` (`500 ms`), and at most `resendShare` (`30 %`) of the video, floor `64 KiB/s`. The video measure is the smaller of the last second and the last quarter-second (`budgetQuarter`, scaled to a second), so a cut of the encoder cuts the resend budget at once instead of a second later.
- **Station brake (`brake.go`):** the interceptor nearest the network follows every video packet out and the browser's transport-wide feedback (TWCC, every `50–100 ms`) on it. Resends get their own transport-wide sequence numbers (the TWCC sequencer sits inside the NACK responder, outside FlexFEC). See [Station brake](#station-brake).
- **Key frame on a clear path (`keyarrival.go`, `resends.go` `pathClear`):** a key frame sent into a path that fell or stopped is lost with the rest, and the browser's next ask for one may be lost too. The station follows the last key frame's packets in the same TWCC feedback. The picture is taken as broken when at least `keyBrokenShare` (`20 %`) of the key frame's packets are missing, or when a packet after it is lost for good (no resend mended it). On each feedback that shows the path clear — of the packets sent in the last `clearWindow` (`150 ms`) before the newest reported one, at least `clearPackets` (`8`) arrived, under `2 %` were lost, the queue is at most `clearQueue` (`40 ms`), and the newest report is under `clearFresh` (`1 s`) old — a broken picture gets a new key frame at once, without waiting for the browser to ask. At most one per `ownKeyFrameGapClear` (`1 s`) after the last key frame left and after the last one made this way.

## Bitrate and frame-rate control

PixelCloud steers the bitrate with the page's **frame-delay-driven** controller (`frontend/src/features/play/rate/bitrate.ts`) within server-side bounds (`station-node/internal/domain/sessions/video_control.go`), plus a station brake that acts only when the path falls ([ADR-0009](../decisions/ADR-0009-station-brake-two-loops.md)):

1. **Detecting congestion before packet loss (`bitrate.ts`):**
   - Tracks frame arrival delay relative to the best recent baseline (`queueMs: 30 ms`, `midQueueMs: 60 ms`, `deepQueueMs: 100 ms`), falling back to RTT rise (`queueRtts: 3`, `rttRiseMs: 150`) when frame timing is unavailable.
   - Cuts bitrate proportionally (`down: 0.9`, `midDown: 0.8`, `deepDown: 0.7`, or `drainMs: 2000` drain target under deep queues) before bufferbloat causes packet loss and freezes.
   - Ignores post-stall keyframe bursts (`stallShare: 0.1`) so a loading screen pause does not trigger unnecessary bitrate drops.
   - Caps bitrate under `coturn` relay (`relayMost: 18_000 kbit/s` to stay under coturn's `max-bps=2500000` / `20 Mbit/s` limit) and direct paths (`most: 25_000 kbit/s`).
2. **Station enforcement (`video_control.go`):**
   - `station-node` treats browser requests as untrusted hints: it clamps requested bitrates to `[min, max]`, rate-limits changes to `bitrateInterval` (`500 ms`), and halves FPS when the requested bitrate falls below the station's floor (`3_000 kbit/s`).
3. **Station brake (emergency loop):** see below. Outside a fall the page's controller steers the bitrate alone.

### Station brake

The page hears a fall of the path one to two seconds late: its stats come once a second, and under a deep queue its cut waits for confirmation. The station sees the same fall within a few hundred milliseconds in TWCC. The brake is the station's second loop for that case only ([ADR-0009](../decisions/ADR-0009-station-brake-two-loops.md)).

1. **Detecting a fall (`pkg/wrtc/brake.go`):** over the last `brakeWindow` (`300 ms`) of packets sent, the queue is at least `brakeQueue` (`120 ms`) — the newest packet's one-way delay over the least seen in `brakeBaseFor` (`10 s`) — and the path delivered under `brakeShare` (`0.7`) of what was sent, with loss of at least `brakeLossShare` (`2 %`) or a queue of at least `brakeDeep` (`300 ms`). A burst after a 4G gap is delivered faster than it was sent and does not trigger it. At most once per `brakeGap` (`1 s`).
2. **Cut (`video_control.go`, `brake`):** the encoder goes at once, past `bitrateInterval`, to `brakeTo` (`0.8`) of what the path delivered — never under the session's `min_bitrate`: when the path stops altogether, what it delivered says nothing of its width. The brake only lowers.
3. **Ceiling after the cut (`brakeCeiling`, `pathQueue`):** the page's requests stay under a station ceiling shaped like GCC's ramp: flat for `brakeHold` (`1 s`), then `×1.25` a second up to the knee (what the path delivered), `×1.05` a second for `brakeNear` (`3 s`), then `×1.25` again. When the least queue of a `brakeStepGap` (`500 ms`) window is over `brakeQueueStand` (`40 ms`), the ceiling steps down to `0.9` of itself and the knee moves there. The least, not each packet: a stream's own queue delays every packet, a noisy Wi-Fi's retries only some. The ceiling ends when it reaches the session's `max`.
4. **Telling the page:** the station sends `{"type":"brake","kbps":N}` on the input data channel with the bitrate it cut to. The page (`bitrate.ts`, `atBrake`) lowers its target there and rests; its own path estimate and its waits are not touched, so it does not stay low after the path comes back.

Validated on the bench (paired runs, 2026-12-17): reaction to a `25 → 3 Mbit/s` cliff `2.5 s → 0.2 s`; reaction in a 4G stall storm `3.3 s → 0.5 s` with bandwidth use `0.40 → 0.61`; under bufferbloat delay p95 `194 → 104 ms` at bandwidth use `0.62 → 0.52`; noisy Wi-Fi and clean paths unchanged within noise.

## Invariants

- The client never bypasses the station's configured `[min, max]` bitrate or maximum FPS.
- The station brake only lowers the bitrate, never under the session's `min_bitrate`, and acts only on a fall; it does not raise the bitrate on its own.
- A `brake` message lowers the page's target only; the page's path estimate stays its own.
- The station makes a key frame on its own only for a broken picture on a clear path: never into a queue over `40 ms`, and never on stale feedback from a stopped path.
- `StationCert` DTLS fingerprint verification runs before media/input channels are trusted.

## Code map

- `station-node/docker/session/video-encoder.py` — live-steered GStreamer VA-API pipeline
- `station-node/docker/session/va-encoders.sh` — the codecs the GPU encodes; `session.sh` (`va_branches`) builds only their encoders
- `station-node/internal/domain/sessions/encoders.go` — the station's check of the session image's encoders; `streaming.Service.KeepCodecs` narrows the offer
- `station-node/internal/domain/sessions/video_control.go` — `videoControl`, `setBitrate`, `brake`, `brakeCeiling`, `pathQueue`, `encoderConnected`
- `station-node/pkg/wrtc/` — `peer.go`, `fec.go`, `playout.go`, `resends.go`, `keyframes.go`, `keyarrival.go`, `brake.go`
- `frontend/src/features/play/rate/bitrate.ts` — `BITRATE` controller, `atBrake`, `parseBrake`
