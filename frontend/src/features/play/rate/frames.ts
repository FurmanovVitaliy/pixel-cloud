// How long the frames of a second took from arriving to the screen: the decoder and the wait
// for the display. Neither the station nor the stats report sees it.
// And how evenly they came and showed: the median, the 95th percentile and the most
// interval, the shows the display missed, and each frame later than 1.5 usual intervals.
export interface FrameTiming {
  meanMs: number
  mostMs: number
  frames: number
  recvGap?: Quantiles
  showGap?: Quantiles
  skipped: number
  late: LateFrame[]
  // How much later than its best the path brings the frames now (FrameDelay); undefined while
  // too few frames came to tell.
  queueMs?: number
  // How much later than the frames just before them they come, the 99th percentile over 30 s:
  // what a buffer must hold to show them evenly.
  spreadMs?: number
}

type Quantiles = [median: number, p95: number, most: number]

// A frame that came or showed late. rtp meets the station's lines of the same frame; t is when
// it came, on the wall clock.
export interface LateFrame {
  rtp: number
  t: number
  recvGap: number
  showGap: number
  shownMs: number
  skipped: number
}

interface FrameWatcher {
  take(): FrameTiming | undefined
  // The queue the frames show now, between the seconds.
  queueNow(): number | undefined
  stop(): void
}

const LATE_SHARE = 1.5
// A second of a choke is all late frames: the first ones tell where it started.
const MOST_LATE = 30

function quantiles(values: number[]): Quantiles | undefined {
  if (values.length === 0) return undefined
  const sorted = [...values].sort((a, b) => a - b)
  const at = (share: number) => round(sorted[Math.min(sorted.length - 1, Math.floor(share * sorted.length))] ?? 0)
  return [at(0.5), at(0.95), round(sorted[sorted.length - 1] ?? 0)]
}

const round = (ms: number) => Math.round(ms * 10) / 10

// A window's least, kept as the values come: each value that can still be the least, oldest first.
class LeastOf {
  private kept: { t: number; v: number }[] = []
  private readonly windowMs: number
  constructor(windowMs: number) {
    this.windowMs = windowMs
  }
  add(t: number, v: number) {
    while (this.kept.length) {
      const tail = this.kept[this.kept.length - 1]
      if (!tail || tail.v < v) break
      this.kept.pop()
    }
    this.kept.push({ t, v })
    this.drop(t)
  }
  drop(now: number) {
    while (this.kept.length) {
      const head = this.kept[0]
      if (!head || head.t >= now - this.windowMs) break
      this.kept.shift()
    }
  }
  least(): number | undefined {
    return this.kept[0]?.v
  }
  clear() {
    this.kept = []
  }
}

// FrameDelay tells the queue on the path from how late the frames come: a frame's delay
// one way, up to a constant, is when it came less its RTP timestamp. The base is the least over
// QUEUE.baseMs; the queue is the least over the last QUEUE.recentMs above it — every frame of the
// last half second came that much later than the best. A queue grows over seconds before loss
// (seen on 4G: 11 s); a single late frame or a 4G gap of 200-280 ms is not one.
export const QUEUE = {
  baseMs: 10_000,
  recentMs: 500,
  rtpPerMs: 90,
  jumpMs: 1_000,
  spreadMs: 30_000,
  spreadShare: 0.99,
  spreadFrames: 60,
} as const

export class FrameDelay {
  private base = new LeastOf(QUEUE.baseMs)
  private recent = new LeastOf(QUEUE.recentMs)
  private last?: { received: number; rtp: number; delay: number }
  private rtpMs = 0
  private since?: number
  // Each frame's delay over the least of the half second up to it, over QUEUE.spreadMs: a 4G gap
  // of 200 ms is 200 for the frames that came at its end, a queue growing over seconds is not.
  private spread: { t: number; v: number }[] = []

  // add takes a frame: when it came (ms, the page's clock) and its RTP timestamp.
  add(received: number, rtp: number) {
    if (this.last) {
      this.rtpMs += ((rtp - this.last.rtp) | 0) / QUEUE.rtpPerMs // 32-bit, wrapping
    }
    const delay = received - this.rtpMs
    // Another timestamp base (a codec switch starts its own payloader): start over.
    if (this.last && Math.abs(delay - this.last.delay) > QUEUE.jumpMs) {
      this.base.clear()
      this.recent.clear()
      this.spread = []
      this.since = undefined
    }
    this.since ??= received
    this.base.add(received, delay)
    this.recent.add(received, delay)
    this.spread.push({ t: received, v: delay - (this.recent.least() ?? delay) })
    while (this.spread.length) {
      const head = this.spread[0]
      if (!head || head.t >= received - QUEUE.spreadMs) break
      this.spread.shift()
    }
    this.last = { received, rtp, delay }
  }

  // spreadMs: undefined until enough frames came to tell.
  spreadMs(): number | undefined {
    if (this.spread.length < QUEUE.spreadFrames) return undefined
    const sorted = this.spread.map((s) => s.v).sort((a, b) => a - b)
    return round(sorted[Math.min(sorted.length - 1, Math.floor(QUEUE.spreadShare * sorted.length))] ?? 0)
  }

  // queueMs at now: undefined until a whole half second came, or when no frame came in it.
  queueMs(now: number): number | undefined {
    if (this.since === undefined || now - this.since < QUEUE.recentMs) return undefined
    this.recent.drop(now)
    const recent = this.recent.least()
    const base = this.base.least()
    return recent === undefined || base === undefined ? undefined : round(recent - base)
  }
}

// watchFrames follows the frames the video shows. requestVideoFrameCallback gives each its time
// of arrival (receiveTime, WebRTC only), the time it will be on the screen, its RTP timestamp
// and how many frames the video presented so far.
export function watchFrames(video: HTMLVideoElement): FrameWatcher {
  if (typeof video.requestVideoFrameCallback !== 'function')
    return { take: () => undefined, queueNow: () => undefined, stop: () => {} }

  let sum = 0
  let most = 0
  let frames = 0
  let recvGaps: number[] = []
  let showGaps: number[] = []
  let skipped = 0
  let late: LateFrame[] = []
  let usualRecv: number | undefined
  let usualShow: number | undefined
  let last: { received?: number; shown: number; presented?: number } | undefined
  let handle = 0
  const delay = new FrameDelay()
  const onFrame = (_now: number, meta: VideoFrameCallbackMetadata) => {
    const received = meta.receiveTime
    if (received !== undefined && meta.rtpTimestamp !== undefined) delay.add(received, meta.rtpTimestamp)
    const ms = meta.expectedDisplayTime - (received ?? Number.NaN)
    if (Number.isFinite(ms) && ms >= 0) {
      sum += ms
      most = Math.max(most, ms)
      frames++
    }
    if (last) {
      const recvGap = received !== undefined && last.received !== undefined ? received - last.received : undefined
      const showGap = meta.expectedDisplayTime - last.shown
      const missed =
        meta.presentedFrames !== undefined && last.presented !== undefined
          ? Math.max(0, meta.presentedFrames - last.presented - 1)
          : 0
      if (recvGap !== undefined && recvGap >= 0) recvGaps.push(recvGap)
      if (showGap >= 0) showGaps.push(showGap)
      skipped += missed
      const lateRecv = recvGap !== undefined && usualRecv !== undefined && recvGap > usualRecv * LATE_SHARE
      const lateShow = usualShow !== undefined && showGap > usualShow * LATE_SHARE
      if ((lateRecv || lateShow) && late.length < MOST_LATE) {
        late.push({
          rtp: meta.rtpTimestamp ?? -1,
          t: Math.round(performance.timeOrigin + (received ?? meta.expectedDisplayTime)),
          recvGap: round(recvGap ?? -1),
          showGap: round(showGap),
          shownMs: round(Number.isFinite(ms) ? ms : -1),
          skipped: missed,
        })
      }
    }
    last = { received, shown: meta.expectedDisplayTime, presented: meta.presentedFrames }
    handle = video.requestVideoFrameCallback(onFrame)
  }
  handle = video.requestVideoFrameCallback(onFrame)

  return {
    take: () => {
      const recvGap = quantiles(recvGaps)
      const showGap = quantiles(showGaps)
      if (recvGap) usualRecv = recvGap[0]
      if (showGap) usualShow = showGap[0]
      const queueMs = delay.queueMs(performance.now())
      const spreadMs = delay.spreadMs()
      const timing =
        frames === 0
          ? undefined
          : { meanMs: sum / frames, mostMs: most, frames, recvGap, showGap, skipped, late, queueMs, spreadMs }
      sum = 0
      most = 0
      frames = 0
      recvGaps = []
      showGaps = []
      skipped = 0
      late = []
      return timing
    },
    queueNow: () => delay.queueMs(performance.now()),
    stop: () => video.cancelVideoFrameCallback(handle),
  }
}
