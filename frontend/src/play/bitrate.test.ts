import { describe, expect, it } from 'vitest'
import { atBrake, atQueue, BITRATE, bitrateMessage, nextBitrate, parseBrake, startBitrate, type BitrateState } from './bitrate'
import { readSample, streamDelay, type StreamSample } from './sample'

// A second of a stream that comes as asked for, through a path of the given round trip.
const second = (over: Partial<StreamSample>): StreamSample => ({
  width: 1920,
  height: 1080,
  fps: 60,
  kbps: 8000,
  lost: 0,
  dropped: 0,
  lostNow: 0,
  receivedNow: 800,
  droppedNow: 0,
  jitterMs: 30,
  decodeMs: 5,
  rttMs: 40,
  ...over,
})

// Seconds of a stream that comes as asked for, with the queue the frames show.
const run = (state: BitrateState, seconds: number, queueMs = 0, sample: Partial<StreamSample> = {}) => {
  for (let i = 0; i < seconds; i++) state = nextBitrate(state, second({ kbps: state.target, ...sample }), queueMs)
  return state
}

describe('the bitrate asked for', () => {
  it("starts at the station's start in the same network, lower over the internet, under the relay's most", () => {
    expect(startBitrate('lan')).toMatchObject({ target: 10_000, most: 25_000, lan: true })
    expect(startBitrate('direct')).toMatchObject({ target: 6000, most: 25_000 })
    expect(startBitrate('relay')).toMatchObject({ target: 6000, most: 18_000 })
  })

  it('starts no higher than the tab asked for lately: a connection again after the path fell', () => {
    expect(startBitrate('direct', 2100).target).toBe(2000)
    expect(startBitrate('direct', 9000).target).toBe(6000)
    expect(startBitrate('lan', 8000)).toMatchObject({ target: 8000, lan: true })
    expect(startBitrate('relay', 300).target).toBe(BITRATE.least)
  })

  it('goes no higher while the frames come and none is decoded: a decoder lost, not a path to fill', () => {
    const before = run(startBitrate('lan'), 3)
    const after = run(before, 30, 0, { decodedNow: 0, droppedNow: 30, decodeMs: undefined })
    expect(after.target).toBe(before.target)
  })

  it('cuts by the loss while the frames come and none is decoded: a path that holds no whole frame', () => {
    // On 4G: 3 Mbit/s asked, 2.9 to 0.2 came with 17-80 % lost, nothing shown;
    // the target stayed at 3 for 30 s, and the connection dropped.
    let state: BitrateState = { ...startBitrate('direct'), target: 3000, over: 1.1, lastKbps: 5269 }
    const seconds: [number, number, number][] = [
      [2881, 57, 272],
      [2128, 40, 199],
      [336, 40, 37],
      [189, 72, 17],
    ]
    for (const [kbps, lostNow, receivedNow] of seconds) {
      state = nextBitrate(state, second({ kbps, lostNow, receivedNow, decodedNow: 0, decodeMs: undefined, fps: 0 }))
    }
    expect(state.target).toBe(BITRATE.least)
  })

  it('keeps the room a fall started at: its next second is what trickled through, not the path', () => {
    // On 4G: 11.5 asked, then 2 came with loss twice.
    let state: BitrateState = { ...startBitrate('direct'), target: 11_500 }
    state = nextBitrate(state, second({ kbps: 11_500 }))
    const fall = second({ kbps: 1900, lostNow: 250, receivedNow: 180 })
    state = nextBitrate(nextBitrate(state, fall), fall)
    expect(state).toMatchObject({ target: 1250, estimate: 11_500 })
    expect(state.cautious).toBeUndefined() // one fall, not two
    // Quickly back to just under the room and no further.
    state = run(state, 28)
    expect(state.target).toBe(10_750)
  })

  it('goes up in small steps for a minute after the path fell again within two minutes', () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 10_000 }
    state = nextBitrate(state, second({ kbps: 10_000 }), 150) // a deep queue: down to 7
    expect(state.target).toBe(7000)
    state = run(state, 6)
    expect(state.target).toBe(9500) // quickly back to just under the room
    state = nextBitrate(state, second({ kbps: 9500 }), 150) // seconds later, deep again
    expect(state).toMatchObject({ target: 6500, cautious: BITRATE.cautiousSeconds })
    state = run(state, 2 + 8) // the rest, then 8 s: two small steps, not four quick ones
    expect(state.target).toBe(7500)
    state = run(state, BITRATE.cautiousSeconds)
    expect(state.cautious).toBe(0)
  })

  it("goes up quickly where the path never filled, up to the station's 25 Mbit/s and no more", () => {
    const state = run(startBitrate('direct'), 2)
    expect(state.target).toBe(7000) // 6000 x 1.15, a step up
    expect(run(startBitrate('direct'), 60).target).toBe(BITRATE.most)
  })

  it("cuts at the first second of a queue, before any loss: under what came, by the encoder's over", () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 12_000, over: 1.1 }
    state = nextBitrate(state, second({ kbps: 13_200 }), 20)
    expect(state.target).toBe(12_000) // under queueMs: calm
    state = nextBitrate(state, second({ kbps: 13_200 }), 35)
    // 13.2 came, a small queue: 13.2 / 1.1 x 0.9 = 10.8, a step down.
    expect(state).toMatchObject({ target: 10_750, estimate: 13_200, rest: 2 })
    // A queue of 60 ms or more takes a fifth.
    const mid = nextBitrate({ ...startBitrate('direct'), target: 10_000 }, second({ kbps: 10_000 }), 70)
    expect(mid.target).toBe(8000)
  })

  it('drains a deep queue or heavy loss harder', () => {
    const state: BitrateState = { ...startBitrate('direct'), target: 10_000 }
    expect(nextBitrate(state, second({ kbps: 10_000 }), 120).target).toBe(7000)
    expect(nextBitrate(state, second({ kbps: 10_000, lostNow: 60, receivedNow: 800 }), 0).target).toBe(7000)
  })

  it('leaves loss without a queue to FlexFEC: the radio, not the bitrate', () => {
    const state: BitrateState = { ...startBitrate('direct'), target: 10_000 }
    expect(nextBitrate(state, second({ kbps: 10_000, lostNow: 30, receivedNow: 900 }), 5).target).toBe(10_000)
    // With a small queue the same loss is the stream's own.
    expect(nextBitrate(state, second({ kbps: 10_000, lostNow: 30, receivedNow: 900 }), 20).target).toBe(9000)
  })

  it('waits after a cut for its effect, goes back quickly to just under where it filled, then in small steps', () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 10_000 }
    state = nextBitrate(state, second({ kbps: 10_000 }), 40) // filled at 10: down to 9
    expect(state.target).toBe(9000)
    state = run(state, 2, 40) // the queue still there: it rests
    expect(state.target).toBe(9000)
    state = run(state, 2) // two calm seconds: up, but no further than 0.95 of where it filled
    expect(state.target).toBe(9500)
    state = run(state, 3) // over that: four calm seconds a step
    expect(state.target).toBe(9500)
    state = run(state, 1)
    expect(state.target).toBe(10_000) // 9.5 x 1.05, a step up
  })

  it('tries the same room less often each time it fills there: 4, 8, 16, 32, then 60 s', () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 10_000 }
    const waits: (number | undefined)[] = []
    // Each fill a step later than a fall lasts (fallSeconds).
    const later = { rest: 0, sinceCut: BITRATE.fallSeconds }
    for (let i = 0; i < 6; i++) {
      state = nextBitrate({ ...state, ...later, target: 10_000 }, second({ kbps: 10_000 }), 40)
      waits.push(state.nearWait)
    }
    expect(waits).toEqual([4, 8, 16, 32, 60, 60])
    // Somewhere else, it starts again.
    state = nextBitrate({ ...state, ...later, target: 14_000 }, second({ kbps: 14_000 }), 40)
    expect(state.nearWait).toBe(4)
  })

  it('does not wait longer for a queue at its least: nothing was tried there, and it starts up in seconds', () => {
    // Seen: a bad start took it to 1 Mbit/s, the Wi-Fi filled there five times, and the
    // doubled wait held it at the least 87 s after the path was calm again.
    let state: BitrateState = { ...startBitrate('direct'), target: BITRATE.least }
    for (let i = 0; i < 5; i++) state = nextBitrate({ ...state, rest: 0 }, second({ kbps: 1100 }), 40)
    expect(state.nearWait).toBe(BITRATE.nearSeconds)
    expect(run(state, 2 + BITRATE.nearSeconds, 0, { kbps: 1100 }).target).toBeGreaterThan(BITRATE.least)
  })

  it("forgets the path's room once the stream goes calm well over it, and goes up quickly again", () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 9500, estimate: 9000, nearWait: 32 }
    state = run(state, 32, 0, { kbps: 9800 }) // within a tenth over: still near it
    expect(state.estimate).toBe(9000)
    state = run({ ...state, calm: 0 }, 32, 0, { kbps: 10_500 })
    expect(state.estimate).toBeUndefined()
    const at = state.target
    expect(run(state, 2).target).toBeGreaterThan(at * 1.1) // ×1.15 in 2 s
  })

  it("falls back to the round trip without the frames' timing", () => {
    // Seen: the least round trip 29 ms; 157 is no queue, 265 is.
    let state: BitrateState = { ...startBitrate('direct'), target: 12_000, leastRtt: 29 }
    state = nextBitrate(state, second({ kbps: 13_000, rttMs: 157 }))
    expect(state.target).toBe(12_000)
    state = nextBitrate(state, second({ kbps: 13_000, rttMs: 265 }))
    expect(state.target).toBeLessThan(12_000)
    // In the player's own network the round trip tells nothing.
    const lan: BitrateState = { ...startBitrate('lan'), leastRtt: 5 }
    expect(nextBitrate(lan, second({ kbps: 10_000, rttMs: 300 })).target).toBe(10_000)
  })

  it("takes a queue while the stream uses little and loses nothing for another's: no cut, no room", () => {
    // Seen: the game loading and the saves going down, 1.7 of 7 Mbit/s coming.
    const state: BitrateState = { ...startBitrate('direct'), target: 7000 }
    const next = nextBitrate(state, second({ kbps: 1700 }), 64)
    expect(next.target).toBe(7000)
    expect(next.estimate).toBeUndefined()
  })

  it('cuts from what came when a path falls, however little, and at once even after a cut', () => {
    // On 4G: 17 Mbit/s, then 2.7 came with loss.
    let state: BitrateState = { ...startBitrate('direct'), target: 16_750, over: 1.04 }
    state = nextBitrate(state, second({ kbps: 4200 }), 822)
    expect(state.target).toBe(2250) // 4.2 / 1.04 x (1 - 822 / BITRATE.drainMs)
    // The next second: 1.5 came, but 4.2 the second before — its rest holds.
    state = nextBitrate(state, second({ kbps: 1500, lostNow: 400, receivedNow: 200 }))
    expect(state.target).toBe(2250)
    // Two seconds of 1.5: far under — down again in its rest, to the least.
    state = nextBitrate(state, second({ kbps: 1500, lostNow: 400, receivedNow: 200 }))
    expect(state.target).toBe(1000)
  })

  it("does not take one second of a gap for the path's room: the more of it and the second before", () => {
    // Seen: 9 Mbit/s, then a second of 0.35 with loss — the cut went to 1.
    let state: BitrateState = { ...startBitrate('direct'), target: 9000 }
    state = nextBitrate(state, second({ kbps: 9000 }), 5)
    state = nextBitrate(state, second({ kbps: 350, lostNow: 35, receivedNow: 100 }))
    expect(state.target).toBe(6250) // 9 x 0.7
  })

  it("takes the second alone under a deep queue: the one before was the fall's own", () => {
    // Cliff 25 -> 3: 19 Mbit/s, cut to 12.75 in the fall; the next second 3 came
    // under a deep queue — the more of it and the fall's 12 would cut to 8.4, held back by the rest.
    let state: BitrateState = { ...startBitrate('direct'), target: 19_000, most: 25_000 }
    state = nextBitrate(state, second({ kbps: 19_000 }), 5)
    state = nextBitrate(state, second({ kbps: 12_000, lostNow: 300, receivedNow: 900 }), 400)
    const fell = state.target
    state = nextBitrate(state, second({ kbps: 3000, lostNow: 200, receivedNow: 300 }), 600)
    expect(state.target).toBeLessThan(fell * BITRATE.fallShare)
    expect(state.target).toBeLessThanOrEqual(3000)
  })

  // Bufferbloat 20 -> 6 Mbit/s with a path queue of 3 s: three
  // cuts at 0.7 of what came, a rest between each, 8 s over 500 ms of delay.
  it('drains a deep queue in BITRATE.drainMs: the first bufferbloat fall', () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 11_750, over: 1.1 }
    state = nextBitrate(state, second({ kbps: 12_177 }), 25)
    state = nextBitrate(state, second({ kbps: 8070 }), 30)
    // 643 ms under 4.6 Mbit/s that came: to 0.68 of it, not 5 Mbit/s from the second before.
    state = nextBitrate(state, second({ kbps: 4596 }), 643)
    expect(state.target).toBe(2750)
  })

  it('cuts the second bufferbloat fall once, deep enough, and holds while the queue drains', () => {
    // 300 ms under 5.3 that came: 3.25, not 6 from the 8.1 of the second before. The next second
    // the queue reads 789 — the frames sent before the cut — and the path's 5.6 comes whatever is
    // asked: the drain's 3 is no lower than the fall share of 3.25, the rest holds.
    let state: BitrateState = { ...startBitrate('direct'), target: 10_000, over: 1.1, lastKbps: 8134 }
    state = nextBitrate(state, second({ kbps: 5323 }), 300)
    expect(state.target).toBe(3250)
    state = nextBitrate(state, second({ kbps: 5612 }), 789)
    expect(state.target).toBe(3250)
  })

  it('the first bufferbloat fall holds too: the queue the cut left behind is no new fall', () => {
    let state: BitrateState = { ...startBitrate('direct'), target: 11_750, over: 1.1 }
    state = nextBitrate(state, second({ kbps: 12_177 }), 25)
    state = nextBitrate(state, second({ kbps: 8070 }), 30)
    state = nextBitrate(state, second({ kbps: 4596 }), 643)
    state = nextBitrate(state, second({ kbps: 5596 }), 1062)
    expect(state.target).toBe(2750)
  })

  it('cuts a deep queue no shallower than BITRATE.deepDown and no deeper than drainLeast', () => {
    for (const queue of [100, 150, 600, 1400, 3000]) {
      const state = nextBitrate(
        { ...startBitrate('direct'), target: 10_000, lastKbps: 10_000 },
        second({ kbps: 10_000 }),
        queue,
      )
      expect(state.target).toBeLessThanOrEqual(10_000 * BITRATE.deepDown)
      expect(state.target).toBeGreaterThanOrEqual(10_000 * BITRATE.drainLeast - BITRATE.step)
    }
  })

  it('drains a queue of 1.4 s in BITRATE.drainMs: to 0.3 of what came, not 0.7', () => {
    const state = nextBitrate(
      { ...startBitrate('direct'), target: 10_000, lastKbps: 10_000 },
      second({ kbps: 6000 }),
      1400,
    )
    expect(state.target).toBe(1750) // 6 x max(0.3, 1 - 1400 / 2000)
  })

  it('cuts a queue under deepQueueMs as before: midDown', () => {
    const state = nextBitrate(
      { ...startBitrate('direct'), target: 10_000, lastKbps: 10_000 },
      second({ kbps: 10_000 }),
      80,
    )
    expect(state.target).toBe(10_000 * BITRATE.midDown)
  })

  it('cuts between the seconds as soon as the frames show a queue', () => {
    const state = nextBitrate({ ...startBitrate('direct'), target: 9000 }, second({ kbps: 9000 }), 5)
    expect(atQueue(state, 20)).toBeUndefined()
    expect(atQueue(state, 40)).toMatchObject({ target: 8000, estimate: 9000, rest: 2 })
    expect(atQueue(state, 150)?.target).toBe(6250)
    // Resting after a cut, or a shallow queue while the stream uses little: nothing.
    expect(atQueue({ ...state, rest: 1 }, 40)).toBeUndefined()
    expect(atQueue({ ...state, lastKbps: 2000 }, 40)).toBeUndefined()
  })

  it('takes a queue right after a stop for the burst behind it, not for the path', () => {
    // Seen: 7 s of a loading game, nothing came; then a key frame of 400-500 KB
    // and the frames behind it — the cut went 5.25 to 1 Mbit/s.
    let state: BitrateState = { ...startBitrate('direct'), target: 5250 }
    state = nextBitrate(state, second({ kbps: 0, fps: 0, jitterMs: undefined }))
    expect(atQueue(state, 150)).toBeUndefined()
    expect(nextBitrate(state, second({ kbps: 1354 }), 150).target).toBe(5250)
    // With loss in it, the burst is cut from what came.
    expect(nextBitrate(state, second({ kbps: 4000, lostNow: 100, receivedNow: 400 }), 150).target).toBeLessThan(5250)
  })

  it('waits for the first frames', () => {
    const state = startBitrate('direct')
    expect(nextBitrate(state, second({ jitterMs: undefined }))).toMatchObject({ target: 6000, calm: 0, rest: 0 })
  })

  it("goes under the station's least when the path holds no more: the station halves the frame rate", () => {
    const state = run(startBitrate('direct'), 30, 150)
    expect(state.target).toBe(BITRATE.least)
  })

  it('is said as a message of the input channel, with the full frame rate kept for fast', () => {
    expect(JSON.parse(bitrateMessage(7000))).toEqual({ type: 'bitrate', kbps: 7000 })
    expect(JSON.parse(bitrateMessage(3000, 'full'))).toEqual({ type: 'bitrate', kbps: 3000, fps: 'full' })
    expect(JSON.parse(bitrateMessage(12000, 'low'))).toEqual({ type: 'bitrate', kbps: 12000, fps: 'low' })
  })
})

describe('readSample', () => {
  const inbound = (over: object) => ({ id: 'v', timestamp: 0, type: 'inbound-rtp', kind: 'video', ...over }) as RTCStats

  it('takes the last second out of two reports', () => {
    const before = inbound({
      bytesReceived: 1_000_000,
      packetsReceived: 1000,
      packetsLost: 2,
      framesDropped: 1,
      jitterBufferDelay: 3,
      jitterBufferEmittedCount: 100,
      totalDecodeTime: 0.5,
      framesDecoded: 100,
      fecPacketsReceived: 10,
      fecPacketsDiscarded: 2,
    })
    const now = inbound({
      bytesReceived: 2_000_000,
      packetsReceived: 1900,
      packetsLost: 5,
      framesDropped: 1,
      jitterBufferDelay: 6,
      jitterBufferEmittedCount: 160,
      totalDecodeTime: 0.8,
      framesDecoded: 160,
      fecPacketsReceived: 100,
      fecPacketsDiscarded: 70,
      frameWidth: 1920,
      frameHeight: 1080,
      framesPerSecond: 60,
      codecId: 'c',
    })
    const pair = {
      id: 'p',
      timestamp: 0,
      type: 'candidate-pair',
      nominated: true,
      state: 'succeeded',
      currentRoundTripTime: 0.08,
      localCandidateId: 'l',
    } as RTCStats
    const local = { id: 'l', timestamp: 0, type: 'local-candidate', candidateType: 'relay' } as RTCStats
    const codec = { id: 'c', timestamp: 0, type: 'codec', mimeType: 'video/H265' } as RTCStats

    const read = readSample([pair, local, codec, now], before as RTCInboundRtpStreamStats)!
    expect(read.sample).toMatchObject({
      kbps: 8000,
      lost: 5,
      lostNow: 3,
      receivedNow: 900,
      droppedNow: 0,
      rttMs: 80,
      path: 'relay',
      fps: 60,
      codec: 'H265',
      fecNow: 90,
      fecUnusedNow: 68,
    })
    expect(read.sample.jitterMs).toBeCloseTo(50)
    expect(read.sample.decodeMs).toBeCloseTo(5)
    expect(streamDelay(read.sample)).toBeCloseTo(95)
  })

  it('gives nothing without video and no rates on the first report', () => {
    expect(readSample([], undefined)).toBeUndefined()
    const first = readSample([inbound({ bytesReceived: 5_000_000, packetsLost: 4 })], undefined)!
    expect(first.sample).toMatchObject({ kbps: 0, lost: 4, lostNow: 0 })
    expect(streamDelay(first.sample)).toBeUndefined()
  })
})

describe("the station's brake", () => {
  it('cuts the page there, as a deep cut of its own', () => {
    const state: BitrateState = { target: 6000, most: 25000, calm: 3, rest: 0, over: 1.1 }
    const cut = atBrake(state, 2100)
    expect(cut?.target).toBeLessThanOrEqual(2100)
    expect(cut?.target).toBeGreaterThan(1500)
    expect(cut?.estimate).toBeCloseTo(2100 / 0.8)
    expect(cut?.rest).toBe(BITRATE.restSeconds)
    expect(cut?.sinceFall).toBe(0)
  })

  it('leaves the wait of the steps near the estimate as it was', () => {
    const state: BitrateState = { target: 3000, most: 25000, calm: 3, rest: 0, estimate: 2600, nearWait: 4 }
    expect(atBrake(state, 2100)?.nearWait).toBe(4)
  })

  it('leaves a page that asks no more', () => {
    expect(atBrake({ target: 2000, most: 25000, calm: 0, rest: 0 }, 2100)).toBeUndefined()
  })

  it('is read from its message only', () => {
    expect(parseBrake('{"type":"brake","kbps":2100}')).toBe(2100)
    expect(parseBrake('{"type":"rumble"}')).toBeUndefined()
    expect(parseBrake('not json')).toBeUndefined()
    expect(parseBrake(new ArrayBuffer(2))).toBeUndefined()
  })
})
