import { useEffect, type RefObject } from 'react'
import { onTvApp } from '@/shared/lib/tvApp'
import { atBrake, atQueue, bitrateMessage, nextBitrate, startBitrate, type BitrateState } from '../rate/bitrate'
import { fpsChoice, type FrameRate } from '../rate/frameRate'
import { watchFrames, type FrameTiming } from '../rate/frames'
import { fixedStream, kbpsAt, pathAsked } from '../rate/ladder'
import { applyLatency, bufferMs, latencyMessage, type BufferTarget } from '../rate/latency'
import { lateMessage, readSample, statsMessage, type StreamSample } from '../rate/sample'
import { lastBitrate } from '../session/resume'
import type { PlaySession } from '../session/session'

// The station may miss a request (its encoder not there yet, two requests too close): the
// last one is said again this often.
const BITRATE_REPEAT_SECONDS = 5
// How long after a second with a loss the buffer keeps its margin for resends (latency.ts — bufferMs).
const LOSSY_SECONDS = 10
// How often the queue is looked at between the seconds: the station takes a new bitrate each
// 500 ms at most (video_control.go, bitrateInterval).
const QUICK_MS = 250
// Seconds of frames coming and none decoded before the TV app connects again.
const UNDECODED_SECONDS = 3
// Off for the owner's AV1 test on the TV: WebView counts no decoded frame for its
// hardware AV1 while the picture shows, and the watchdog connected again every few seconds.
const WATCHDOG = false

// What the page knows of the stream: the last second of it and the bitrate asked for.
export interface StreamStatus {
  sample?: StreamSample
  target?: number
  // The browser's own buffer the page asked for, undefined where it cannot be asked; and the one
  // the station pins through the packets (bufferMs).
  buffer?: BufferTarget
  pinnedMs?: number
  // From a frame's arrival to the screen over the last second.
  shown?: FrameTiming
}

// useStreamRate measures the stream of the connection each second and asks the station for its
// bitrate, frame rate and buffer over the input channel. The refs are the session's: the channel,
// the station's last brake, the codec asked for and the second the stats overlay reads.
export function useStreamRate(refs: {
  peer: RTCPeerConnection | null
  video: RefObject<HTMLVideoElement | null>
  channel: RefObject<RTCDataChannel | null>
  stationBrake: RefObject<number | undefined>
  streamInfo: RefObject<StreamStatus>
  statsRef: RefObject<boolean>
  frameRateRef: RefObject<FrameRate>
  codec: RefObject<string | undefined | null>
  session: RefObject<PlaySession | null>
}) {
  const {
    peer,
    video,
    channel: channelRef,
    stationBrake: stationBrakeRef,
    streamInfo: streamInfoRef,
    statsRef,
    frameRateRef,
    codec: codecRef,
    session: sessionRef,
  } = refs
  // Once a second: what the browser tells of the stream, and the bitrate the station is asked
  // for after it. A new connection starts over, as its path may be another — but no
  // higher than the tab asked lately.
  useEffect(() => {
    if (!peer) return
    streamInfoRef.current = {}
    let before: RTCInboundRtpStreamStats | undefined
    let bitrate: BitrateState | undefined
    let asked: number | undefined
    let sinceAsked = 0
    let pinned: number | undefined
    // Seconds left of the buffer's margin for resends: LOSSY_SECONDS after the last second with a loss.
    let lossSeconds = 0
    const frames = video.current ? watchFrames(video.current) : undefined
    // A step of the ladder: the address's bitrate and frame rate, the regulator's choice unused.
    const fixed = fixedStream(location.search)
    let seconds = 0
    // Seconds in a row the frames came and none was decoded.
    let undecoded = 0
    const timer = window.setInterval(async () => {
      let reports: RTCStats[]
      try {
        reports = [...(await peer.getStats()).values()]
      } catch {
        return // the connection is closed
      }
      // Asked again each second: a new receiver, or a browser that let the request go.
      const buffer = applyLatency(peer.getReceivers())
      const read = readSample(reports, before)
      if (!read) return
      before = read.video
      const { sample } = read
      // The TV's decoder dies with a GPU reset and WebView has no H.265 of its own to fall back to:
      // frames come and are all dropped. A new connection brings a new decoder.
      undecoded = sample.decodedNow === 0 && sample.receivedNow > 0 && sample.droppedNow > 0 ? undecoded + 1 : 0
      if (WATCHDOG && undecoded >= UNDECODED_SECONDS && (onTvApp() || codecRef.current)) {
        undecoded = 0
        if (sample.codec?.toUpperCase() === 'AV1') codecRef.current = undefined
        sessionRef.current?.restartStream()
        return
      }
      const shown = frames?.take()
      // The station holds the browser's buffer to it, as much as the frames' spread asks
      // within the delay's budget.
      const path = pathAsked(location.search) ?? sample.path
      lossSeconds = sample.lostNow > 0 || (sample.nacksNow ?? 0) > 0 ? LOSSY_SECONDS : Math.max(0, lossSeconds - 1)
      const pinnedMs = bufferMs(
        location.search,
        bitrate?.leastRtt,
        shown?.spreadMs,
        pinned,
        path === 'lan',
        lossSeconds > 0,
      )
      pinned = pinnedMs
      // One regulator for either choice: the queue the frames show moves it.
      if (bitrate) bitrate = nextBitrate(bitrate, sample, shown?.queueMs)
      else if (sample.path && path) bitrate = startBitrate(path, lastBitrate.load())
      const target = bitrate ? (kbpsAt(fixed, seconds++) ?? bitrate.target) : undefined
      if (target !== undefined) lastBitrate.save(target)
      const frameRate = fixed.frameRate ?? frameRateRef.current
      streamInfoRef.current = { sample, target, buffer, shown, pinnedMs }

      const ch = channelRef.current
      if (!ch || ch.readyState !== 'open') return
      if (statsRef.current)
        ch.send(statsMessage(sample, target, shown, { mode: 'fast', ms: pinnedMs }, frameRate, bitrate?.estimate))
      if (statsRef.current && shown?.late.length) ch.send(lateMessage(shown.late))
      ch.send(latencyMessage(pinnedMs))
      if (target === undefined) return
      sinceAsked++
      if (target !== asked || sinceAsked >= BITRATE_REPEAT_SECONDS) {
        ch.send(bitrateMessage(target, fpsChoice(frameRate)))
        asked = target
        sinceAsked = 0
      }
    }, 1000)
    // Between the seconds: a queue the frames show is cut at once, unless a step of
    // the ladder holds the bitrate.
    const quick = window.setInterval(() => {
      if (!bitrate || fixed.kbps !== undefined || fixed.ladder) return
      const braked = stationBrakeRef.current
      stationBrakeRef.current = undefined
      const queue = frames?.queueNow()
      const cut =
        (braked === undefined ? undefined : atBrake(bitrate, braked)) ??
        (queue === undefined ? undefined : atQueue(bitrate, queue))
      if (!cut) return
      bitrate = cut
      const ch = channelRef.current
      if (!ch || ch.readyState !== 'open') return
      ch.send(bitrateMessage(cut.target, fpsChoice(fixed.frameRate ?? frameRateRef.current)))
      asked = cut.target
      sinceAsked = 0
    }, QUICK_MS)
    return () => {
      window.clearInterval(timer)
      window.clearInterval(quick)
      frames?.stop()
    }
  }, [peer, video, channelRef, stationBrakeRef, streamInfoRef, statsRef, frameRateRef, codecRef, sessionRef])
}
