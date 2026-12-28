import type { FrameRate } from './frameRate'
import type { ConnectionPath } from '../session/ice'

// A step of the ladder: ?bitrate=<kbit/s> in the page's address takes the
// bitrate out of the regulator's hands, ?fps=30|60 the frame rate out of the player's, so that
// each step is measured as it is. The station still keeps the bitrate within its own limits.
// ?ladder=3000,5000,8000 walks the steps by itself, ?step=<seconds> each (120 by default), and
// stays on the last: the player only plays.
export interface FixedStream {
  kbps?: number
  frameRate?: FrameRate
  ladder?: number[]
  stepSeconds?: number
}

const STEP_SECONDS = 120

// kbpsAt is the bitrate of the step the connection is on after so many seconds.
export function kbpsAt(fixed: FixedStream, seconds: number): number | undefined {
  if (!fixed.ladder) return fixed.kbps
  const step = Math.floor(seconds / (fixed.stepSeconds ?? STEP_SECONDS))
  return fixed.ladder[Math.min(step, fixed.ladder.length - 1)]
}

const LEAST = 1_000
const MOST = 25_000 // the page's most (bitrate.ts, BITRATE.most)

export function fixedStream(search: string): FixedStream {
  const params = new URLSearchParams(search)
  const asked = params.get('bitrate') ?? ''
  const kbps = /^\d+$/.test(asked) ? Number(asked) : NaN
  const fps = params.get('fps')
  const inRange = (n: number) => Number.isInteger(n) && n >= LEAST && n <= MOST
  const steps = (params.get('ladder') ?? '')
    .split(',')
    .filter((w) => /^\d+$/.test(w))
    .map(Number)
    .filter(inRange)
  const stepSeconds = Number(params.get('step') ?? NaN)
  return {
    ...(steps.length
      ? { ladder: steps, stepSeconds: Number.isInteger(stepSeconds) && stepSeconds >= 10 ? stepSeconds : STEP_SECONDS }
      : {}),
    kbps: inRange(kbps) ? kbps : undefined,
    frameRate: fps === '30' || fps === '60' ? fps : undefined,
  }
}

// statsAsked: ?stats=1 opens the stream's stats from the start, so the page sends its seconds to
// the station's log without a press of the button — an automated browser cannot press it.
export function statsAsked(search: string): boolean {
  return new URLSearchParams(search).get('stats') === '1'
}

// pathAsked: ?path=lan|direct|relay is the path the regulator and the buffer plan for, in place of
// the one the connection found: a test station on the player's own host is always "lan" to the
// page, and its emulated network trouble stands for the internet's.
export function pathAsked(search: string): ConnectionPath | undefined {
  const path = new URLSearchParams(search).get('path')
  return path === 'lan' || path === 'direct' || path === 'relay' ? path : undefined
}
