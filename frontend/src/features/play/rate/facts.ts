import type { FrameTiming } from './frames'
import { totalDelay, type StreamSample } from './sample'

// The last second of the stream in the few words the player reads: the HUD's pill and the session's
// menu say the same.
export interface StreamFacts {
  // The picture by its shorter side: 1440p.
  picture: string
  fps: string
  codec: string
  path: string
  // From a frame of the game to the screen.
  delay: string
  rate: string
  health: 'good' | 'fair' | 'bad'
}

export const pathName = (path: StreamSample['path']) =>
  path === 'relay' ? 'Via server' : path === 'lan' ? 'Local network' : path ? 'Direct' : ''

export const mbit = (kbps: number) => `${(kbps / 1000).toFixed(1)} Mbps`

// More than this many ms from the game to the screen is felt in the hands.
const SLOW_MS = 150
const LATE_MS = 100
// Packets lost in a second: a few are a glitch, more is a picture that falls apart.
const MANY_LOST = 20

// healthOf looks at what the connection does to the picture. Few frames are not its fault: a game may
// draw no more.
function healthOf(sample: StreamSample, delay: number | undefined): StreamFacts['health'] {
  if (sample.lostNow > MANY_LOST || (sample.freezesNow ?? 0) > 0 || (delay ?? 0) > SLOW_MS) return 'bad'
  if (sample.lostNow > 0 || sample.droppedNow > 2 || (delay ?? 0) > LATE_MS) return 'fair'
  return 'good'
}

export function streamFacts(sample: StreamSample | undefined, shown?: FrameTiming): StreamFacts | null {
  if (!sample?.width) return null
  const delay = totalDelay(sample, shown)
  return {
    picture: Math.min(sample.width, sample.height) + 'p',
    fps: sample.fps + ' fps',
    codec: sample.codec ?? '',
    path: pathName(sample.path),
    delay: delay === undefined ? '' : Math.round(delay) + ' ms',
    rate: sample.kbps > 0 ? mbit(sample.kbps) : '',
    health: healthOf(sample, delay),
  }
}
