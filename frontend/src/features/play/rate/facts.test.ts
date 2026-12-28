import { expect, it } from 'vitest'
import { streamFacts } from './facts'
import type { StreamSample } from './sample'

const sample: StreamSample = {
  width: 2560,
  height: 1440,
  fps: 60,
  kbps: 24_300,
  lost: 40,
  dropped: 2,
  lostNow: 0,
  receivedNow: 900,
  droppedNow: 0,
  jitterMs: 12,
  decodeMs: 4,
  rttMs: 20,
  path: 'lan',
  codec: 'AV1',
}

it('says nothing before the first picture', () => {
  expect(streamFacts(undefined)).toBeNull()
  expect(streamFacts({ ...sample, width: 0, height: 0 })).toBeNull()
})

it('names the picture by its shorter side, either way round', () => {
  expect(streamFacts(sample)).toMatchObject({
    picture: '1440p',
    fps: '60 fps',
    codec: 'AV1',
    path: 'Local network',
    rate: '24.3 Mbps',
    health: 'good',
  })
  expect(streamFacts({ ...sample, width: 1440, height: 2560 })?.picture).toBe('1440p')
})

it('leaves out what the browser does not know', () => {
  const facts = streamFacts({ ...sample, codec: undefined, path: undefined, jitterMs: undefined, kbps: 0 })
  expect(facts).toMatchObject({ codec: '', path: '', delay: '', rate: '' })
})

it('tells a glitch from a connection that spoils the picture', () => {
  const health = (now: Partial<StreamSample>) => streamFacts({ ...sample, ...now })?.health
  expect(health({ lostNow: 3 })).toBe('fair')
  expect(health({ lostNow: 60 })).toBe('bad')
  expect(health({ freezesNow: 1 })).toBe('bad')
  expect(health({ rttMs: 400 })).toBe('bad')
  // A game may draw no more than this.
  expect(health({ fps: 24 })).toBe('good')
})
