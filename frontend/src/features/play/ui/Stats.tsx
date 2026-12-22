import { useEffect, useState } from 'react'
import { BITRATE } from '../rate/bitrate'
import { findPlayerPad } from '@/shared/pad/gamepad'
import { totalDelay } from '../rate/sample'
import type { StreamStatus } from '../model/useStreamRate'

interface Line {
  label: string
  value: string
}

const ms = (value: number | undefined, digits = 0) => (value === undefined ? '—' : `${value.toFixed(digits)} ms`)
const mbit = (kbps: number) => `${(kbps / 1000).toFixed(1)} Mbit/s`

// Stats shows the last second of the stream, once a second, like the session spike did.
export function Stats({
  stream,
  input,
}: {
  stream: () => StreamStatus
  input: () => { channel: string; sent: number }
}) {
  const [lines, setLines] = useState<Line[]>([])

  useEffect(() => {
    const timer = window.setInterval(() => {
      const next: Line[] = []
      const { sample, target, shown, pinnedMs } = stream()
      if (sample) {
        next.push(
          { label: 'Video', value: `${sample.width}×${sample.height} · ${sample.fps} fps` },
          { label: 'Codec', value: sample.codec ?? '—' },
          { label: 'Bitrate', value: mbit(sample.kbps) },
        )
        // What the station was asked for; it gives its own most when asked for more.
        if (target !== undefined) next.push({ label: 'Target', value: target >= BITRATE.most ? 'max' : mbit(target) })
        next.push(
          { label: 'Lost', value: `${sample.lost} packets` },
          { label: 'Jitter buffer', value: ms(sample.jitterMs) },
          { label: 'Decode', value: ms(sample.decodeMs, 1) },
          { label: 'Dropped', value: `${sample.dropped} frames` },
        )
        // Since the connection came up: each key frame is a burst the buffer grows on.
        if (sample.keyFrames !== undefined)
          next.push({ label: 'Key frames', value: `${sample.keyFrames} · ${sample.keyFramesAsked ?? '—'} asked` })
        if (sample.rttMs !== undefined) next.push({ label: 'RTT', value: ms(sample.rttMs) })
        // The buffer the station pins: 30 on an even path, more when the frames come in gaps.
        if (pinnedMs !== undefined) next.push({ label: 'Buffer', value: `${pinnedMs} ms` })
        // From a frame of the game to the screen: the station (estimated), half the round trip,
        // the buffer, the decoder and the wait for the display.
        next.push({ label: 'Delay', value: ms(totalDelay(sample, shown)) })
        // From a frame's arrival to the screen: the decoder and the wait for the display.
        if (shown) next.push({ label: 'Display', value: `${ms(shown.meanMs)} · max ${ms(shown.mostMs)}` })
        // FlexFEC repair packets of the second, and those the browser did not use.
        if (sample.fecNow !== undefined)
          next.push({ label: 'FEC', value: `${sample.fecNow} · ${sample.fecUnusedNow ?? '—'} unused` })
        // Straight from the station, or through the VPS's relay when that was not possible.
        if (sample.path)
          next.push({
            label: 'Path',
            value: sample.path === 'relay' ? 'via server' : sample.path === 'lan' ? 'local network' : 'direct',
          })
      }
      const status = input()
      next.push({ label: 'Input', value: `${status.channel} · ${status.sent} sent` })
      // How the browser reads the pad: a pad it does not know comes "raw", with its buttons
      // and axes in the driver's order instead of the Standard Gamepad layout.
      const pad = findPlayerPad(navigator.getGamepads())
      if (pad) {
        const pressed = pad.buttons.flatMap((b, i) => (b.value > 0.1 ? [`b${i}`] : []))
        const moved = pad.axes.flatMap((a, i) => (Math.abs(a) > 0.3 ? [`a${i}`] : []))
        next.push({ label: 'Pad', value: `${pad.mapping || 'raw'} · ${pad.buttons.length}b ${pad.axes.length}a` })
        next.push({ label: 'Pressed', value: [...pressed, ...moved].join(' ') || '—' })
      }
      setLines(next)
    }, 1000)
    return () => window.clearInterval(timer)
  }, [stream, input])

  if (lines.length === 0) return null
  return (
    <dl className="tabular grid grid-cols-[auto_auto] gap-x-4 gap-y-1 rounded-xl bg-black/70 px-4 py-3 text-[12px] backdrop-blur-md">
      {lines.map((l) => (
        <div key={l.label} className="contents">
          <dt className="text-muted">{l.label}</dt>
          <dd className="text-right font-semibold">{l.value}</dd>
        </div>
      ))}
    </dl>
  )
}
