import { describe, expect, it } from 'vitest'
import { applyLatency, bufferMs, latencyMessage } from './latency'

const receiver = (kind: string, buffered: boolean) =>
  ({ track: { kind }, ...(buffered ? { jitterBufferTarget: null } : {}) }) as unknown as RTCRtpReceiver

describe('applyLatency', () => {
  it('asks every receiver for no buffer of its own: the station pins it', () => {
    const receivers = [receiver('video', true), receiver('audio', true)]
    expect(applyLatency(receivers)).toBe(0)
    expect(receivers.map((r) => (r as unknown as { jitterBufferTarget: unknown }).jitterBufferTarget)).toEqual([0, 0])
  })

  it('tells a browser that cannot be asked', () => {
    expect(applyLatency([receiver('video', false)])).toBeUndefined()
  })
})

describe('latencyMessage', () => {
  it('tells the station the buffer to pin: it bounds it through the packets, where the page cannot', () => {
    expect(JSON.parse(latencyMessage(30))).toEqual({ type: 'latency', mode: 'fast', ms: 30 })
  })
})

describe('bufferMs', () => {
  it('pins 30 ms on an even path, or what the address asks for: FEC covers single losses', () => {
    expect(bufferMs('', 40)).toBe(30)
    expect(bufferMs('', 40, 5)).toBe(30)
    expect(bufferMs('?buffer=20', 40, 200)).toBe(20)
    expect(bufferMs('?buffer=junk', 40)).toBe(30)
  })

  it('holds the frames that come late, within what 120 ms of the whole delay leaves', () => {
    // 35 ms of spread, up to the next ten: 40; on a path that loses packets a margin for resends: 50.
    expect(bufferMs('', 44, 35)).toBe(40)
    expect(bufferMs('', 44, 35, undefined, false, true)).toBe(50)
    // 4G gaps of 200 ms: 120 - 7 station - 22 half the round trip - 10 decoder - 8
    // display leaves 73: 70.
    expect(bufferMs('', 44, 200)).toBe(70)
    // A far path keeps 30 at least.
    expect(bufferMs('', 200, 200)).toBe(30)
  })

  it("keeps the player's own network at ~50 ms of the whole delay: 30 of buffer", () => {
    // The home Wi-Fi: 70-90 ms of buffer took the delay from 31 to 86 ms.
    expect(bufferMs('', 10, 200, undefined, true)).toBe(30)
    expect(bufferMs('', 10, 200, 70, true)).toBe(60) // down a step a second from what it was
  })

  it('goes back down a step a second once the gaps are gone', () => {
    expect(bufferMs('', 44, 0, 70)).toBe(60)
    expect(bufferMs('', 44, 200, 30)).toBe(70) // up at once
  })
})
