# ADR-0006: Single frame-delay bitrate controller (latency > quality > fps)

- Status: accepted
- Date: 2026-12-08
- Related: [`../engineering/streaming.md`](../engineering/streaming.md), [`../engineering/performance.md`](../engineering/performance.md), [`ADR-0002-station-initiates-webrtc.md`](ADR-0002-station-initiates-webrtc.md)
- Supersedes: none
- Amended by: [`ADR-0009-station-brake-two-loops.md`](ADR-0009-station-brake-two-loops.md) — a station brake acts on a fall of the path

## Context

Cloud gaming over consumer Wi-Fi and 4G faces sudden bandwidth cliffs, deep operator queues (bufferbloat), short stalls, and noisy RTT jitter. Earlier experiments with multiple rate-control heuristics and alternative congestion signals produced conflicting targets, sawtooth collapses, or multi-second standing queues.

## Decision

Standardize on **one browser-side frame-delay bitrate controller** (`frontend/src/features/play/rate/bitrate.ts`) paired with station-side enforcement (`station-node/internal/domain/sessions/video_control.go`), optimizing strictly in order: **latency > picture quality > frame rate**.

- Detect queue growth from inter-frame arrival delay relative to the recent minimum (`BITRATE.queueMs: 30`, `deepQueueMs: 100`) and cut early before packet loss occurs.
- Drain deep queues aggressively (`drainMs: 2000`), while ignoring post-stall keyframe bursts (`stallShare: 0.1`) so a brief network pause does not collapse bitrate.
- When available bitrate drops below `stationLeast` (`3,000 kbit/s`), halve the frame rate rather than building latency.

## Consequences

- One single source of truth governs bitrate requests, avoiding oscillation between competing controllers.
- Contributors have a single module (`frontend/src/features/play/rate/bitrate.ts`) and paired A/B evaluation framework ([`../engineering/performance.md`](../engineering/performance.md)) for tuning.

## Alternatives considered and rejected

- **Ignoring RTT step increases on noisy paths:** improved noisy-Wi-Fi utilization (`0.42 -> 0.97`) but regressed 4G `p50`/`p95` latency (`90/106 -> 109/126 ms`) and doubled lossy freezes because normal 4G jitter triggered the step detector.
- **Cutting relative to a 20-second rolling noise floor:** learned the stream's own standing queue on 4G, leaving `30–40 ms` queues uncut for `10–33 s` and worsening bufferbloat freezes.
- **Routing bitrate requests over a dedicated `pad` data channel:** did not speed up cliff reaction (`1.8–2.1 s`), because the delay comes from the controller's confirmation window rather than data-channel transport.
- **Shortening step-up pauses near the ceiling:** did not accelerate recovery because `250 kbit/s` steps still collided with the path limit.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
