import { STATION_MS } from './sample'

// The browser's buffer, one way for every player (the same bound for all): the page
// pins it to what the frames' spread asks within the delay's budget, and the player chooses only
// the frame rate. Until then the player chose Responsive (30 ms) or Quality (the browser's own,
// later 1.5 round trips): two knobs — the buffer and a bitrate cap — that are the service's to set.

// Not every browser has it yet: null is the browser's own choice.
interface BufferedReceiver {
  jitterBufferTarget?: number | null
}

// What the browser holds to: undefined where it cannot be asked.
export type BufferTarget = number | null | undefined

// applyLatency asks the receivers of a connection for no buffer of their own — the station pins
// it through the packets (latencyMessage) — and tells what the video's receiver holds to. Audio
// is asked too: the browser keeps the two in step, and the sound's buffer would hold the picture
// back.
export function applyLatency(receivers: readonly RTCRtpReceiver[]): BufferTarget {
  let video: BufferTarget
  for (const receiver of receivers) {
    const r = receiver as unknown as BufferedReceiver
    if (!('jitterBufferTarget' in r)) continue
    if (r.jitterBufferTarget !== 0) {
      try {
        r.jitterBufferTarget = 0
      } catch {
        continue
      }
    }
    if (receiver.track?.kind === 'video') video = r.jitterBufferTarget
  }
  return video
}

// latencyMessage tells the station the buffer to pin: it bounds the browser's buffer with the
// playout-delay extension of the video packets, which WebKit reads though the page cannot ask it
// Exactly that many ms, not none: libwebrtc gives frames of a zero buffer no time to be
// shown at, and WebKit shows none of them (iPad: 60 frames decoded, the picture
// still). "fast" is the word the station reads for a pinned buffer (station-node pkg/wrtc
// playout.go). Sent each second, so a new connection or a restarted station hears it too.
export function latencyMessage(ms: number): string {
  return JSON.stringify({ type: 'latency', mode: 'fast', ms })
}

// The whole delay the buffer may take its share of, from the game to the screen: the
// bound over the internet (120 ms), and in the player's own network what it was there
// before the buffer followed the spread (~50 ms: at 70-90 ms of buffer the delay went 31 -> 86 ms on
// the home Wi-Fi). The rest of the way: the station (STATION_MS), half the
// round trip, the decoder and the display.
const BUFFER = {
  least: 30,
  step: 10,
  // Over the spread only while the path loses packets: a resend needs the time of a round trip in
  // the buffer (lossy, without it 8.6 -> 11.2 freezes in 5 min); on a path that loses none rounding
  // the spread up to the next ten is margin enough (4g-good 105 -> 95 ms from capture to the
  // screen). The spread stays the 99th percentile — the 95th left 4G's gaps of 200 ms to freeze.
  marginMs: 10,
  decodeMs: 10,
  displayMs: 8,
  budgetMs: { internet: 120, lan: 60 },
} as const

// bufferMs is the browser's buffer for the next second: enough to show evenly
// the frames that come late (the spread, FrameDelay) — and a margin for resends while the path loses
// packets (lossy) — within what the whole delay
// leaves of its budget, never under 30 ms (FlexFEC covers single losses; WebKit shows nothing
// at 0). On an even path it is 30; when 4G brings frames in gaps it grows at once to what the
// budget leaves (~70 ms on 4G), and back down a step a second when the gaps are 30 s gone.
// ?buffer=N in the page's address sets it by hand. In tens of ms.
export function bufferMs(
  search: string,
  leastRttMs: number | undefined,
  spreadMs?: number,
  last?: number,
  lan?: boolean,
  lossy?: boolean,
): number {
  const asked = Number(new URLSearchParams(search).get('buffer') ?? NaN)
  if (Number.isFinite(asked) && asked >= 0) return Math.round(asked)
  const tens = (ms: number, round: (n: number) => number) => round(ms / BUFFER.step) * BUFFER.step
  const rtt = leastRttMs ?? 0
  const budget = lan ? BUFFER.budgetMs.lan : BUFFER.budgetMs.internet
  const room = tens(budget - STATION_MS - rtt / 2 - BUFFER.decodeMs - BUFFER.displayMs, Math.floor)
  const want = tens((spreadMs ?? 0) + (lossy ? BUFFER.marginMs : 0), Math.ceil)
  const next = Math.max(BUFFER.least, Math.min(want, room))
  return last !== undefined && next < last ? Math.max(next, last - BUFFER.step) : next
}
