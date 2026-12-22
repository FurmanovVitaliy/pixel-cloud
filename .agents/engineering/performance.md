# Streaming performance and benchmark methodology

> Purpose: document how PixelCloud evaluates streaming latency, freezes, and bandwidth utilization, the validated baseline numbers, and the controller/encoder approaches that were tested and rejected.
> Scope: synthetic network-impairment test methodology, latency breakdown, validated 1080p/1440p baselines, and rejected optimizations; excludes raw private benchmark logs and internal test-harness scripts.
> Status: CURRENT
> Verified against: `04aa682` (2026-12-18)
> Primary code paths:
>   - frontend/src/features/play/rate/bitrate.ts
>   - frontend/src/features/play/rate/sample.ts
>   - station-node/docker/session/session.sh
>   - station-node/docker/session/video-encoder.py
>   - station-node/internal/domain/sessions/video_control.go
> Related docs:
>   - streaming.md
>   - ../decisions/ADR-0002-station-initiates-webrtc.md
>   - ../decisions/ADR-0006-single-frame-delay-bitrate-controller.md
>   - ../decisions/ADR-0009-station-brake-two-loops.md
> Update triggers:
>   - frontend/src/features/play/rate/bitrate.ts
>   - station-node/docker/session/video-encoder.py
>   - station-node/docker/session/session.sh
>   - changes to default max_height, bitrate ceilings, or encoder pipeline

## 1. Optimization priorities and acceptance thresholds

PixelCloud optimizes the stream in strict priority order: **latency > picture quality > frame rate**. When available bandwidth drops below the station minimum (`3,000 kbit/s` in `frontend/src/features/play/rate/bitrate.ts — BITRATE.stationLeast`), the station halves the frame rate rather than building queue latency or dropping into macroblocking.

A streaming change is evaluated against these acceptance limits:

| Metric | Target | Notes |
|---|---|---|
| Frame delay `p50` / `p95` | `<= 80 ms` / `<= 120 ms` | Measured as `RTT/2 + browser jitterBufferDelay + decode` |
| Freezes `>= 200 ms` (outside network stalls) | `<= 1` per 5 min, max `<= 500 ms` | Total transport blackout is physical and excluded from freeze budgets |
| Bandwidth utilization | `>= 0.85` | Share of available capacity on clean seconds, capped at `25 Mbit/s` (`BITRATE.most`) |
| Consecutive seconds above capacity | `<= 2 s` | Controller must cut before queue growth causes packet loss |

## 2. Network impairment scenarios

Streaming changes are tested across emulated network profiles (`tc netem` and rate shaping) plus a scene-cut stress test:

| Scenario class | Characteristics | Failure mode targeted |
|---|---|---|
| Clean Wi-Fi | `40 Mbit/s`, `5 ms` RTT | Baseline latency, `25 Mbit/s` utilization, zero freezes |
| Bandwidth cliff & recovery | `25 -> 3 -> 25 Mbit/s` step | Overshoot freeze on drop, slow recovery after recovery |
| Network stalls | `1–15 s` complete packet drop | Post-stall keyframe burst (`400–500 KB`) misread as congestion |
| Good 4G | `14–20 Mbit/s` with RTT jitter | Latency inflation from jitter buffer vs real queue |
| Bufferbloat | Deep cellular/ISP queue (`1–1.8 s`) | Slow queue drain; requires aggressive drain cut (`drainMs: 2000`) |
| Radio packet loss | `0.5–5%` random loss without queue | Distinguishing radio loss (FlexFEC) from congestion loss |
| Constrained uplink | Narrow return path | Delayed RTCP / NACK / client bitrate requests |
| Long RTT & heavy jitter | `40–150 ms` RTT, `10–100 ms` jitter | False queue triggers from path variance |
| Noisy Wi-Fi & Wi-Fi edge | `20–40 Mbit/s` with `5–20 ms` RTT spikes | Sawtooth bitrate collapse from transient RTT steps |
| Scene-cut I-frame spike | Full-screen high-motion transition | Oversized IDR frame overflowing link buffer |
| Weak client decode | CPU/memory-throttled software decode | Decoder queue growth vs network queue |

## 3. Measurement methodology and boundaries

- **Paired runs over single runs:** Identical runs of a bandwidth-cliff scenario can vary by `0.17` in bandwidth utilization and `5 s` in freeze time due to timing alignment. Changes are evaluated via paired A/B runs (at least 2 runs per scenario on each side) under the same host load, accepting a change only when the target scenario improves and no other scenario regresses beyond run-to-run noise.
- **Transport frame delay vs capture-to-display latency:**
  - *Transport frame delay* = `RTT/2 + browser jitterBufferDelay + decode` (`frontend/src/features/play/rate/sample.ts — streamDelay`).
  - *Capture-to-display ("glass") latency* adds station capture, VA-API post-processing, encoding, and RTP packetization (`4–6 ms` at 1080p; `12–15 ms` at 1440p before buffer-copy tuning), excluding game rendering before compositor presentation and display scanout.
- **Capture copy boundary:** `station-node/docker/session/session.sh` uses `pipewiresrc ... always-copy=true` so `vapostproc` does not read directly from gamescope's `MemFd` buffer. That copy (`~1 ms` at 1080p, `~1.7 ms` at 1440p) occurs inside `pipewiresrc` before the `capture` timestamp.

## 4. Validated baselines and key findings

### Clean Wi-Fi and latency breakdown (1080p synthetic clip, emulated netem)

On a clean `40 Mbit/s`, `5 ms` RTT path at `1080p`:
- **Frame delay:** `46–50 ms` (`p50`) / `61–62 ms` (`p95`) — passes `<= 80 / <= 120 ms`.
- **Freezes:** `0 s` over 5-minute runs.
- **Bandwidth utilization:** `0.996–0.997` of the `25 Mbit/s` ceiling.

Across impaired paths, **browser `jitterBufferDelay` accounts for over half of total frame delay** everywhere except long-RTT links (where propagation delay dominates):

| Path profile | `RTT/2` (ms) | Browser buffer per frame (ms) | Frame delay median (ms) |
|---|---|---|---|
| Clean Wi-Fi (`40 Mbit/s`) | `6–9` | `39–40` | `46–50` |
| Noisy Wi-Fi | `16–20` | `59–70` | `84–95` |
| Good 4G | `32–34` | `57–59` | `89–94` |
| Radio loss (`lossy`) | `32–33` | `67–75` | `100–106` |
| Long RTT | `82–84` | `43–49` | `122–132` |

### 1080p vs 1440p encoder cost and `always-copy`

Testing `1440p60` against `1080p60` on the same source clip showed that `1440p` raised `p50` glass latency on clean Wi-Fi from `55 ms` to `66 ms` (and `104 -> 125 ms` on noisy Wi-Fi), because station capture-to-send latency jumped from `4–6 ms` (`1080p`) to `12–15 ms` (`1440p`).

Enabling `always-copy=true` on `pipewiresrc` in `station-node/docker/session/session.sh` cut `1440p` VA-API `encode_ms` from `10.8 ms` to `4.9 ms` and brought station capture-to-send latency down from `16.5–19 ms` to `7.6–10 ms`. When `max_height` is unset, `VideoConfig.sizeFor` (`station-node/internal/domain/sessions/config.go`) keeps `Width × Height` (`1080p`), while the station installer template (`station-node/internal/install/files/config.yaml.tmpl`) defaults to `max_height: 1440` and `bitrate: 35000`.

### Dynamic `min-qp` on scene cuts

On AMD VCN hardware encoding (`vah265enc`), a scene cut with an unconstrained quantizer floor produced `1.4 MB` I-frames at `25 Mbit/s`, causing packet loss and `3.2 s` freezes even on clean Wi-Fi. Scaling `min-qp` dynamically with target bitrate (`station-node/docker/session/video-encoder.py — min_qp_for`, floor `24` at `25 Mbit/s` and above, `+4` per halving of bitrate, capped at `40`) capped peak scene-cut I-frames at `~181 KB`, eliminated scene-cut freezes on clean Wi-Fi, and dropped clean-Wi-Fi `p50`/`p95` delay from `95/108 ms` to `49–51/61–65 ms`.

### Station brake (paired runs, 2026-12-17)

The station brake ([ADR-0009](../decisions/ADR-0009-station-brake-two-loops.md), [streaming.md](streaming.md#station-brake)) against the page's controller alone, two full sets per side:

| Scenario | Metric | Without | With |
|---|---|---|---|
| Bandwidth cliff `25 → 3 Mbit/s` | reaction | `2.45 s` | `0.2 s` |
| 4G stall storm | reaction / bandwidth use / longest freeze | `3.3 s` / `0.40` / `13.3 s` | `0.5 s` / `0.61` / `10.7 s` |
| Radio loss (`lossy`) | freezes per 5 min | `10.2` | `5.1` |
| Bufferbloat | delay `p95` / bandwidth use | `194 ms` / `0.62` | `104 ms` / `0.52` |
| Noisy Wi-Fi | bandwidth use | `0.71` | `0.69` (within noise) |

### AV1 against H.265 (AMD VCN4, 2026-12-18)

- **Encoder cost at 2560×1440** (1800 frames, CBR `20 Mbit/s`, no game load): `vah265enc` `3.4–3.5 ms` a frame at any `target-usage`; `vaav1enc` `8.9 ms` at the default `4`, `15.7 ms` at `7`, `3.9 ms` at `1`. The session runs `vaav1enc` at `target-usage=1`.
- **Picture at 8 Mbit/s asked** (1080p60 Big Buck Bunny, paired, 2 runs per side): VMAF `96.1–96.2 → 99.2–99.8`, 5th percentile `84–87 → 97.7–99.5`; AV1 sent `5.8 Mbit/s` against `8.9` for H.265, as the encoder had nothing more to spend on this clip.
- **Under the controller:** on this clip AV1 sends about `0.66` of the target, and the page raises its target only while the stream fills at least `0.8` of it, so the target settles lower (about `9.5` against `13.4 Mbit/s`). On a bandwidth cliff and in a 4G stall storm AV1 froze `2.5–3 s` longer per 3 minutes than H.265 in every paired set; the cause is not yet known.
- **Glass latency across codecs** on the bench reflects the bench browser's decoder and jitter buffer, which changed sign between paths; AV1 frames do arrive slightly less evenly (spread `p95` `+2–3 ms`).

## 5. Approaches tested and rejected

Contributors modifying the bitrate controller or transport should avoid repeating these rejected experiments:

1. **Ignoring RTT step increases on noisy paths:** Treating a `3–5 s` RTT step as a baseline shift instead of a queue improved noisy-Wi-Fi utilization (`0.42 -> 0.97`), but regressed 4G `p50`/`p95` latency (`90/106 -> 109/126 ms`) and doubled freezes on lossy paths (`5.1 -> 9.6` per 5 min). On 4G, normal `20–40 ms` inter-frame jitter triggered the step detector and prevented queue cuts for up to `10 s`.
2. **Cutting only above a 20-second rolling noise floor:** Computing queue depth relative to a 20-second median delay floor raised 4G utilization (`0.55 -> 0.73`), but the rolling median learned the stream's own standing queue, leaving `30–40 ms` queues uncut for `10–33 s` and worsening bufferbloat freezes (`0.9 -> 10.4 s`).
3. **Moving bitrate requests to a dedicated `pad` data channel:** Routing client bitrate requests over a separate data channel did not improve bandwidth-cliff reaction time (`1.8–2.1 s`). The `~1 s` reaction delay comes from the controller's confirmation window distinguishing a real bandwidth drop from a brief stall (`frontend/src/features/play/rate/bitrate.ts`), not data-channel transport latency.
4. **Shortening step-up pause near the ceiling:** Reducing the wait timer near the previous congestion point failed to speed up recovery after a cliff because step size was still `250 kbit/s` (`BITRATE.step`) and still collided with the path ceiling.
