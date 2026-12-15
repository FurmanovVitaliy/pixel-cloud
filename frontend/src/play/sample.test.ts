import { describe, expect, it } from 'vitest'
import { STATION_MS, statsMessage, totalDelay, type StreamSample } from './sample'

const sample: StreamSample = {
  width: 1920,
  height: 1080,
  fps: 60,
  kbps: 8500,
  lost: 40,
  dropped: 2,
  keyFrames: 12,
  keyFramesAsked: 1,
  lostNow: 3,
  receivedNow: 900,
  droppedNow: 0,
  jitterMs: 120.4,
  decodeMs: 7.6,
  rttMs: 61.2,
  fecNow: 20,
  fecUnusedNow: 18,
}

describe('statsMessage', () => {
  // The names are what the station reads.
  it('gives the station the second in whole numbers', () => {
    expect(
      JSON.parse(
        statsMessage(
          sample,
          9000,
          { meanMs: 14.4, mostMs: 31.6, frames: 60, recvGap: [16.6, 17, 33], skipped: 1, late: [] },
          { mode: 'fast', ms: 30 },
          '30',
        ),
      ),
    ).toEqual({
      type: 'stats',
      stats: {
        rtt: 61,
        jitter: 120,
        decode: 8,
        delay: 159,
        kbps: 8500,
        target: 9000,
        fps: 60,
        lost: 3,
        received: 900,
        dropped: 0,
        key_frames: 12,
        key_frames_asked: 1,
        shown_ms: 14,
        shown_max_ms: 32,
        fec: 20,
        fec_unused: 18,
        mode: 'fast',
        buffer_ms: 30,
        frame_rate: '30',
        recv_gap: [16.6, 17, 33],
        show_gap: [],
        skipped: 1,
        freezes: -1,
        freeze_ms: -1,
        queue_ms: -1,
        estimate_kbps: -1,
      },
    })
  })

  it('sends the estimate whole: the station reads it as an integer and dropped a line with a fraction', () => {
    // A cut on a fall estimated 20000 x 1.07…, and the station logged no line of
    // the page's for 14-53 s.
    const { stats } = JSON.parse(statsMessage(sample, 20_000, undefined, undefined, undefined, 21_456.78))
    expect(stats.estimate_kbps).toBe(21_457)
  })

  it('marks what the browser did not have with -1', () => {
    const { stats } = JSON.parse(
      statsMessage(
        {
          ...sample,
          jitterMs: undefined,
          rttMs: undefined,
          keyFrames: undefined,
          fecNow: undefined,
          fecUnusedNow: undefined,
        },
        undefined,
      ),
    )
    expect(stats).toMatchObject({
      rtt: -1,
      jitter: -1,
      delay: -1,
      target: -1,
      key_frames: -1,
      shown_ms: -1,
      shown_max_ms: -1,
      fec: -1,
      fec_unused: -1,
      mode: '',
      buffer_ms: -1,
      frame_rate: '',
    })
  })
})

describe('totalDelay', () => {
  // From a frame in the game to the screen: the station's capture and encoding (estimated), half
  // the round trip, and the frame's time from arriving to the screen (buffer, decoder, display).
  it('adds the station, the way there and the display', () => {
    expect(
      totalDelay({ ...sample, rttMs: 40 }, { meanMs: 17, mostMs: 30, frames: 60, skipped: 0, late: [] }),
    ).toBeCloseTo(STATION_MS + 20 + 17)
  })

  it('takes the buffer and the decoder where the browser does not say when frames are shown', () => {
    expect(totalDelay({ ...sample, rttMs: 40, jitterMs: 10, decodeMs: 7 }, undefined)).toBeCloseTo(STATION_MS + 20 + 17)
    expect(totalDelay({ ...sample, jitterMs: undefined }, undefined)).toBeUndefined()
  })
})
