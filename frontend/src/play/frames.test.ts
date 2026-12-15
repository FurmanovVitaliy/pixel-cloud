import { describe, expect, it } from 'vitest'
import { FrameDelay, QUEUE, watchFrames } from './frames'

// A video that shows the given frames: each is received at `received` and shown at `shown`.
function videoShowing() {
  let callback: ((now: number, meta: VideoFrameCallbackMetadata) => void) | undefined
  const video = {
    requestVideoFrameCallback: (cb: typeof callback) => {
      callback = cb
      return 1
    },
    cancelVideoFrameCallback: () => {
      callback = undefined
    },
  }
  const show = (received: number, shown: number, more: Partial<VideoFrameCallbackMetadata> = {}) =>
    callback?.(shown, { receiveTime: received, expectedDisplayTime: shown, ...more } as VideoFrameCallbackMetadata)
  return { video: video as unknown as HTMLVideoElement, show, watching: () => callback !== undefined }
}

describe('watchFrames', () => {
  it('tells how long each frame took from arriving to the screen: the decoder and the wait for it', () => {
    const v = videoShowing()
    const frames = watchFrames(v.video)
    v.show(100, 110)
    v.show(116, 146)
    v.show(133, 141)
    expect(frames.take()).toMatchObject({ meanMs: 16, mostMs: 30, frames: 3 })
    // Each second is its own.
    expect(frames.take()).toBeUndefined()
    v.show(150, 160)
    expect(frames.take()).toMatchObject({ meanMs: 10, mostMs: 10, frames: 1 })
    frames.stop()
    expect(v.watching()).toBe(false)
  })

  it('tells nothing where the browser does not say when a frame came', () => {
    const v = videoShowing()
    const frames = watchFrames(v.video)
    v.show(Number.NaN, 110)
    expect(frames.take()).toBeUndefined()
    expect(watchFrames({} as HTMLVideoElement).take()).toBeUndefined()
  })

  // how evenly the frames come and show, and which came late, by their RTP timestamp.
  it('tells the intervals of a second and the frames later than 1.5 usual ones', () => {
    const v = videoShowing()
    const frames = watchFrames(v.video)
    for (let i = 0; i < 10; i++) v.show(i * 16, i * 16 + 10, { rtpTimestamp: i * 1500, presentedFrames: i })
    expect(frames.take()).toMatchObject({ recvGap: [16, 16, 16], showGap: [16, 16, 16], skipped: 0, late: [] })
    v.show(160, 170, { rtpTimestamp: 15000, presentedFrames: 10 })
    v.show(220, 236, { rtpTimestamp: 16500, presentedFrames: 13 })
    const second = frames.take()
    expect(second?.recvGap?.[2]).toBe(60)
    expect(second?.skipped).toBe(2)
    expect(second?.late).toHaveLength(1)
    expect(second?.late[0]).toMatchObject({ rtp: 16500, recvGap: 60, showGap: 66, shownMs: 16, skipped: 2 })
  })
})

describe('FrameDelay', () => {
  // Frames at 60 fps from t0, each `lag` ms later than its RTP timestamp says.
  const frames = (delay: FrameDelay, from: number, count: number, lag: (i: number) => number, rtp0 = 1000) => {
    for (let i = 0; i < count; i++) delay.add(from + i * (1000 / 60) + lag(i), rtp0 + Math.round(i * 1500))
  }

  it('tells nothing until half a second of frames came', () => {
    const delay = new FrameDelay()
    frames(delay, 0, 20, () => 0)
    expect(delay.queueMs(300)).toBeUndefined()
    expect(delay.queueMs(600)).toBe(0)
  })

  it('sees a queue that grows over a second, frame by frame', () => {
    const delay = new FrameDelay()
    frames(delay, 0, 60, () => 0)
    // The path fills: each frame 1 ms later than the last, from 1 s on. The queue is the least
    // of the last half second: the frames of half a second ago, ~30 ms late.
    frames(delay, 1000, 60, (i) => i, 1000 + 60 * 1500)
    const queue = delay.queueMs(2000)!
    expect(queue).toBeGreaterThanOrEqual(25)
    expect(queue).toBeLessThan(25 + QUEUE.recentMs / 50)
  })

  it('does not take a 4G gap of 250 ms for a queue: the frames come in a burst after it', () => {
    const delay = new FrameDelay()
    frames(delay, 0, 60, () => 0)
    // 15 frames held 250 ms and let go at once, then even again.
    frames(delay, 1000, 15, (i) => 250 - i * (1000 / 60), 1000 + 60 * 1500)
    frames(delay, 1250, 60, () => 0, 1000 + 75 * 1500)
    for (const now of [1100, 1300, 1600, 2000, 2200]) expect(delay.queueMs(now) ?? 0).toBeLessThan(30)
  })

  it('follows the RTP timestamp over its wrap', () => {
    const delay = new FrameDelay()
    frames(delay, 0, 60, () => 0, 2 ** 32 - 30 * 1500)
    expect(delay.queueMs(1000)).toBe(0)
  })

  it('starts over when the timestamps jump: another payloader after a codec switch', () => {
    const delay = new FrameDelay()
    frames(delay, 0, 60, () => 0)
    frames(delay, 1000, 60, () => 0, 123_456_789)
    expect(delay.queueMs(1400)).toBeUndefined()
    expect(delay.queueMs(1999)).toBe(0)
  })
})

describe('FrameDelay spread', () => {
  const at60 = (i: number) => i * (1000 / 60)

  it('is none on an even path', () => {
    const delay = new FrameDelay()
    for (let i = 0; i < 600; i++) delay.add(at60(i), 1000 + i * 1500)
    expect(delay.spreadMs()).toBe(0)
  })

  it('holds a 4G gap of 200 ms every 5 s: the frames at its end came that much late', () => {
    const delay = new FrameDelay()
    for (let i = 0; i < 1800; i++) {
      // Every 300th frame starts a gap: it and the next 11 are held and let go together.
      const inGap = i % 300 < 12
      const received = inGap ? at60(i - (i % 300)) + 200 : at60(i)
      delay.add(received, 1000 + i * 1500)
    }
    expect(delay.spreadMs()).toBeGreaterThanOrEqual(150)
  })

  it('does not take a queue growing over seconds for a spread', () => {
    const delay = new FrameDelay()
    // 120 ms over 10 s: only what it grows in half a second, 6 ms, not the 120.
    for (let i = 0; i < 600; i++) delay.add(at60(i) + i * 0.2, 1000 + i * 1500)
    expect(delay.spreadMs()).toBeLessThan(10)
  })
})
