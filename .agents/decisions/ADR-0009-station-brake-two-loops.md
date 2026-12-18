# ADR-0009: Station brake — a second, emergency loop beside the page's controller

- Status: accepted
- Date: 2026-12-17
- Related: [`ADR-0006-single-frame-delay-bitrate-controller.md`](ADR-0006-single-frame-delay-bitrate-controller.md), [`../engineering/streaming.md`](../engineering/streaming.md)
- Supersedes: none (amends ADR-0006: the page's controller is no longer the only one)

## Context

The page's frame-delay controller (ADR-0006) reacts to a sudden fall of the path one to two seconds late. Its stats come once a second, and a deep cut waits for confirmation so that a short stall does not collapse the bitrate. On a `25 → 3 Mbit/s` cliff, the stream stayed over the path for about 2 s, and resends of the lost packets kept the queue full for about 1 s more.

The station sees the same fall within a few hundred milliseconds in the browser's transport-wide feedback (TWCC). It cannot see what the player's device can decode or show. So the station cannot replace the page's controller.

## Decision

Add a **station brake**: a second loop that acts only when the path falls (`station-node/pkg/wrtc/brake.go`, `station-node/internal/domain/sessions/video_control.go`).

- **Detecting a fall:** in TWCC over the last `300 ms`, the queue is deep and the path delivered well under what was sent.
- **Cut:** the encoder goes at once to `0.8` of what the path delivered, never under the session's `min_bitrate`. The brake only lowers.
- **Ceiling after the cut:** the page's requests stay under a station ceiling that rises like GCC's ramp. The ceiling steps down while the least queue of each `500 ms` stays high, and it ends at the session's maximum.
- **Telling the page:** the station sends a `brake` message on the input data channel. The page lowers its target there, but keeps its own estimate of the path.
- **Resend budget:** resends follow the last quarter-second of video, so a cut of the encoder cuts them at once.

Outside a fall the page's controller still steers the bitrate alone, as in ADR-0006.

## Consequences

- Bench, paired runs: a cliff is caught in about `0.2 s` instead of `2.5 s`.
- In a 4G stall storm, reaction drops from `3.3` to `0.5 s`.
- Under bufferbloat, delay p95 drops from `194` to `104 ms`. The cost is less bandwidth used: `0.62 → 0.52`.
- Noisy Wi-Fi and clean paths are unchanged within noise.
- Two loops write to one encoder. The rule that keeps them apart: the station only lowers the bitrate and holds a ceiling, and the page only asks under it.
- The input data channel now also carries a station-to-page message.

## Alternatives considered and rejected

- **A fixed hold after the brake:** the page's next request went over the path again, and the stream fell a second time.
- **A ceiling that rises by time alone:** it went over the path again 5–6 s later.
- **Stepping the ceiling down on each packet's queue:** a noisy Wi-Fi's own 40–50 ms of retries looked like congestion, and the bitrate went to the floor.
- **Cutting to what the path delivered without a floor:** when the path stopped altogether, the brake cut to near zero, and the page climbed back for a minute.
- **Treating the brake as the page's own deep cut:** the page took the cut as its estimate of the path, and stayed low after the path came back.
- **A pacer at 2.5× the stream's own rate:** it delayed large frames on clean paths and doubled delay p95. A pacer needs an estimate of the path's width, which this loop does not make.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
