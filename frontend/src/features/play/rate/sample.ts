import type { FrameTiming, LateFrame } from './frames'
import { connectionPath, type ConnectionPath } from '../session/ice'

// What the browser tells of the stream over the last second. The overlay shows it and the
// bitrate the station is asked for follows it.
export interface StreamSample {
  width: number
  height: number
  fps: number
  kbps: number
  // Since the connection came up.
  lost: number
  dropped: number
  // Key frames decoded and asked for: each is many times an ordinary frame.
  keyFrames?: number
  keyFramesAsked?: number
  // Over the last second.
  lostNow: number
  // Packets the browser asked again over the last second (NACK): a loss its resend mended is no
  // loss in lostNow; undefined where the browser does not count them.
  nacksNow?: number
  receivedNow: number
  droppedNow: number
  // Frames decoded over the last second; undefined in the first.
  decodedNow?: number
  // What the browser adds to the latency of each frame: its buffer and the decoder.
  jitterMs?: number
  decodeMs?: number
  // The round trip to the station, without the browser's buffering.
  rttMs?: number
  path?: ConnectionPath
  // The video's codec, as the browser names it: H264, H265, AV1.
  codec?: string
  // FlexFEC repair packets over the last second, and those of them the browser did not need
  // or could not use; undefined where the browser does not count them.
  fecNow?: number
  fecUnusedNow?: number
  // The browser's own freezes of the last second and their length; undefined where
  // the browser does not count them.
  freezesNow?: number
  freezeMsNow?: number
}

// Not in every browser's stats yet.
interface FreezeStats {
  freezeCount?: number
  totalFreezesDuration?: number
}

// readSample reads the inbound video out of a getStats() report; before is the report of a
// second ago. Undefined while no video comes in.
export function readSample(
  reports: RTCStats[],
  before: RTCInboundRtpStreamStats | undefined,
): { sample: StreamSample; video: RTCInboundRtpStreamStats } | undefined {
  const video = reports.find((r) => r.type === 'inbound-rtp' && (r as RTCInboundRtpStreamStats).kind === 'video') as
    RTCInboundRtpStreamStats | undefined
  if (!video) return undefined
  const pair = reports.find((r) => r.type === 'candidate-pair' && (r as RTCIceCandidatePairStats).nominated) as
    RTCIceCandidatePairStats | undefined

  const since = <K extends keyof RTCInboundRtpStreamStats>(key: K): number =>
    ((video[key] as number | undefined) ?? 0) - ((before?.[key] as number | undefined) ?? 0)
  const emitted = since('jitterBufferEmittedCount')
  const decoded = since('framesDecoded')
  const rtt = pair?.currentRoundTripTime

  return {
    video,
    sample: {
      width: video.frameWidth ?? 0,
      height: video.frameHeight ?? 0,
      fps: Math.round(video.framesPerSecond ?? 0),
      kbps: before ? Math.round((since('bytesReceived') * 8) / 1000) : 0,
      lost: video.packetsLost ?? 0,
      dropped: video.framesDropped ?? 0,
      keyFrames: video.keyFramesDecoded,
      keyFramesAsked: video.pliCount,
      lostNow: before ? Math.max(0, since('packetsLost')) : 0,
      nacksNow: video.nackCount === undefined || !before ? undefined : since('nackCount'),
      receivedNow: before ? since('packetsReceived') : 0,
      droppedNow: before ? since('framesDropped') : 0,
      decodedNow: before ? decoded : undefined,
      jitterMs: emitted > 0 ? (since('jitterBufferDelay') / emitted) * 1000 : undefined,
      decodeMs: decoded > 0 ? (since('totalDecodeTime') / decoded) * 1000 : undefined,
      rttMs: rtt === undefined ? undefined : rtt * 1000,
      path: connectionPath(reports),
      fecNow: video.fecPacketsReceived === undefined || !before ? undefined : since('fecPacketsReceived'),
      fecUnusedNow: video.fecPacketsDiscarded === undefined || !before ? undefined : since('fecPacketsDiscarded'),
      freezesNow: freezes(video) === undefined || !before ? undefined : (freezes(video) ?? 0) - (freezes(before) ?? 0),
      freezeMsNow:
        freezeSeconds(video) === undefined || !before
          ? undefined
          : Math.round(((freezeSeconds(video) ?? 0) - (freezeSeconds(before) ?? 0)) * 1000),
      codec: (reports.find((r) => r.id === video.codecId) as { mimeType?: string } | undefined)?.mimeType?.replace(
        /^video\//i,
        '',
      ),
    },
  }
}

const freezes = (video: RTCInboundRtpStreamStats) => (video as FreezeStats).freezeCount
const freezeSeconds = (video: RTCInboundRtpStreamStats) => (video as FreezeStats).totalFreezesDuration

// statsMessage tells the station what the browser saw of the stream over the last second, for
// the station's log: the buffer and the delay are seen nowhere else. -1 is a value the
// browser did not have.
export function statsMessage(
  sample: StreamSample,
  target: number | undefined,
  shown?: FrameTiming,
  pinned?: { mode: string; ms: number },
  frameRate?: string,
  estimate?: number,
): string {
  const ms = (v: number | undefined) => (v === undefined ? -1 : Math.round(v))
  return JSON.stringify({
    type: 'stats',
    stats: {
      rtt: ms(sample.rttMs),
      jitter: ms(sample.jitterMs),
      decode: ms(sample.decodeMs),
      delay: ms(streamDelay(sample)),
      kbps: sample.kbps,
      target: target ?? -1,
      fps: sample.fps,
      lost: sample.lostNow,
      received: sample.receivedNow,
      dropped: sample.droppedNow,
      key_frames: sample.keyFrames ?? -1,
      key_frames_asked: sample.keyFramesAsked ?? -1,
      // From arriving to the screen: the decoder and the wait for the display.
      shown_ms: ms(shown?.meanMs),
      shown_max_ms: ms(shown?.mostMs),
      // FlexFEC repair packets of the second, and those the browser did not use.
      fec: ms(sample.fecNow),
      fec_unused: ms(sample.fecUnusedNow),
      // The player's choice and the buffer the page pinned for it.
      mode: pinned?.mode ?? '',
      buffer_ms: ms(pinned?.ms),
      // The player's frame rate: 30, 60 or auto; fps above is what came.
      frame_rate: frameRate ?? '',
      // How evenly the frames came and showed, and the browser's freezes.
      recv_gap: shown?.recvGap ?? [],
      show_gap: shown?.showGap ?? [],
      skipped: shown?.skipped ?? -1,
      freezes: sample.freezesNow ?? -1,
      freeze_ms: sample.freezeMsNow ?? -1,
      // The queue the frames show, and the path's room as the regulator knows it.
      queue_ms: ms(shown?.queueMs),
      estimate_kbps: ms(estimate),
    },
  })
}

// lateMessage tells the station the frames of the second that came or showed late: by the RTP
// timestamp it finds its own and the encoder's lines of each.
export function lateMessage(late: readonly LateFrame[]): string {
  return JSON.stringify({
    type: 'late',
    late: late.map((f) => ({
      rtp: f.rtp,
      t: f.t,
      recv_gap: f.recvGap,
      show_gap: f.showGap,
      shown_ms: f.shownMs,
      skipped: f.skipped,
    })),
  })
}

// streamDelay is how late the player sees a frame the station sent: the way there, the
// browser's buffer and the decoder. The station's own capture and encoding are not in it.
export function streamDelay(sample: StreamSample): number | undefined {
  if (sample.jitterMs === undefined) return undefined
  return (sample.rttMs ?? 0) / 2 + sample.jitterMs + (sample.decodeMs ?? 0)
}

// STATION_MS is the station's share of a frame's way, estimated: capture to RTP 2-3 ms (vah265enc) and on average
// half of gamescope's 8 ms composite at 120 Hz.
export const STATION_MS = 7

// totalDelay is how late the player sees a frame of the game: the station's share, the way there,
// and the frame's time from arriving to the screen — the browser's buffer, the decoder and the
// wait for the display — or, where the browser does not say when frames are shown, the buffer and
// the decoder alone. streamDelay stays what the bitrate follows.
export function totalDelay(sample: StreamSample, shown: FrameTiming | undefined): number | undefined {
  const there = (sample.rttMs ?? 0) / 2
  if (shown) return STATION_MS + there + shown.meanMs
  if (sample.jitterMs === undefined) return undefined
  return STATION_MS + there + sample.jitterMs + (sample.decodeMs ?? 0)
}
