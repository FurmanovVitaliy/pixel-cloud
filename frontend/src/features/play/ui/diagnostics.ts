import { findPlayerPad } from '@/shared/pad/gamepad'
import type { StreamStatus } from '../model/useStreamRate'
import { BITRATE } from '../rate/bitrate'
import { mbit, pathName } from '../rate/facts'
import { totalDelay } from '../rate/sample'

export type InputStatus = () => { channel: string; sent: number }

type Line = [label: string, value: string]

const ms = (value: number | undefined, digits = 0) => (value === undefined ? '—' : `${value.toFixed(digits)} ms`)

// diagnosticLines is every number of the last second of the stream.
export function diagnosticLines({ sample, target, shown, pinnedMs }: StreamStatus, input: InputStatus): Line[] {
  const lines: Line[] = []
  if (sample) {
    lines.push(
      ['Video', `${sample.width}×${sample.height} · ${sample.fps} fps`],
      ['Codec', sample.codec ?? '—'],
      ['Bitrate', mbit(sample.kbps)],
    )
    // What the station was asked for; it gives its own most when asked for more.
    if (target !== undefined) lines.push(['Target', target >= BITRATE.most ? 'max' : mbit(target)])
    lines.push(
      ['Lost', `${sample.lost} packets`],
      ['Jitter buffer', ms(sample.jitterMs)],
      ['Decode', ms(sample.decodeMs, 1)],
      ['Dropped', `${sample.dropped} frames`],
    )
    // Since the connection came up: each key frame is a burst the buffer grows on.
    if (sample.keyFrames !== undefined)
      lines.push(['Key frames', `${sample.keyFrames} · ${sample.keyFramesAsked ?? '—'} asked`])
    if (sample.rttMs !== undefined) lines.push(['Round trip', ms(sample.rttMs)])
    // The buffer the station pins: 30 on an even path, more when the frames come in gaps.
    if (pinnedMs !== undefined) lines.push(['Buffer', `${pinnedMs} ms`])
    // From a frame of the game to the screen: the station (estimated), half the round trip,
    // the buffer, the decoder and the wait for the display.
    lines.push(['Delay', ms(totalDelay(sample, shown))])
    // From a frame's arrival to the screen: the decoder and the wait for the display.
    if (shown) lines.push(['Display', `${ms(shown.meanMs)} · max ${ms(shown.mostMs)}`])
    // FlexFEC repair packets of the second, and those the browser did not use.
    if (sample.fecNow !== undefined) lines.push(['FEC', `${sample.fecNow} · ${sample.fecUnusedNow ?? '—'} unused`])
    // Straight from the station, or through the VPS's relay when that was not possible.
    if (sample.path) lines.push(['Path', pathName(sample.path)])
  }
  const status = input()
  lines.push(['Input', `${status.channel} · ${status.sent} sent`])
  // How the browser reads the pad: a pad it does not know comes "raw", with its buttons
  // and axes in the driver's order instead of the Standard Gamepad layout.
  const pad = findPlayerPad(navigator.getGamepads?.() ?? [])
  if (pad) {
    const pressed = pad.buttons.flatMap((b, i) => (b.value > 0.1 ? [`b${i}`] : []))
    const moved = pad.axes.flatMap((a, i) => (Math.abs(a) > 0.3 ? [`a${i}`] : []))
    lines.push(
      ['Pad', `${pad.mapping || 'raw'} · ${pad.buttons.length}b ${pad.axes.length}a`],
      ['Pressed', [...pressed, ...moved].join(' ') || '—'],
    )
  }
  return lines
}
