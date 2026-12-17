import type { ConnectionPath } from './ice'
import { streamDelay, type StreamSample } from './sample'

// The bitrate the station is asked for follows the queue on the path: a stream too
// heavy for the path first comes later and later, and only seconds after that loses packets —
// and with a small buffer every loss is a freeze. The page cuts at the queue, before the loss,
// and goes up in small steps near where the path last filled, less often each time it filled
// there again. The station keeps the request within its own limits; under its least it halves
// the frame rate instead.
export const BITRATE = {
  // The station's most (session.video.bitrate), kept by the owner over the 30 at which the picture
  // stops getting better.
  most: 25_000, // kbit/s
  least: 1_000,
  step: 250,
  // A new connection starts where the station starts it (station-node video_control.go,
  // startBitrate), in its own network higher: the way up finds the room either way.
  lanStart: 10_000,
  directStart: 6_000,
  relayStart: 6_000,
  // The relay passes 20 Mbit/s a connection (deploy/vps/config/turnserver.conf, max-bps).
  relayMost: 18_000,
  // The station's own least (station-node config.go, min_bitrate): under it the station halves
  // the frame rate. The page asks under it when the path holds no more: the frame rate
  // is the lowest priority.
  stationLeast: 3_000,
  // The path is filling: every frame of the last half second came this much later than the
  // best of 10 s (FrameDelay). On 4G the queue grew 57 -> 265 -> 608 ms of round trip over 11 s
  // before the first loss.
  queueMs: 30,
  // A queue this deep is drained harder.
  deepQueueMs: 100,
  // Loss with even a small queue is the stream's own; alone, under heavyLossShare, it is the
  // radio's, and FlexFEC's to mend.
  lossShare: 0.02,
  lossQueueMs: 15,
  heavyLossShare: 0.05,
  // Without the frames' timing: a round trip over max(this many times its least, the least and
  // rttRiseMs) is a queue. The round trip comes each 2-3 s.
  queueRtts: 3,
  rttRiseMs: 150,
  // The least round trip follows a path that became longer this fast (ms a second).
  rttDriftMs: 0.5,
  // Under what came, by how deep the queue is: the queue goes, and the stream stays near the path's
  // room. A tenth for a small one: at 0.85 for any and 0.7 from 100 ms the cuts were 29 % in the
  // median, and 21 s went by before the stream was back at 90 %.
  down: 0.9,
  midQueueMs: 60,
  midDown: 0.8,
  deepDown: 0.7,
  // A queue told by the round trip alone, without the frames' timing.
  blindDown: 0.85,
  // Under a deep queue the cut leaves the path room to drain it in drainMs: what came less the
  // queue's share of drainMs, no deeper than drainLeast of it and no shallower than deepDown. At
  // 0.7 of what came a queue of 0.6-1.8 s took three cuts and 8 s to drain, the stream 8 % under a
  // path of 6 Mbit/s after the first (bufferbloat 20 -> 6).
  drainMs: 2000,
  drainLeast: 0.3,
  // A second in which under this share of the request came is a stop — a loading game, a path
  // that paused — and the frames after it come in a burst behind its first, a key frame of
  // 400-500 KB: a queue then, without loss, is the burst's, not the path's. Taken for the path's
  // it cut 5.25 to 1 Mbit/s from the 0 of the stop.
  stallShare: 0.1,
  // After a cut its effect must show before the next step — unless what came asks for under this
  // share of the request: the path fell.
  restSeconds: 2,
  fallShare: 0.6,
  // Up to just under where the path filled (nearShare of it), quickly; over that, in small steps.
  farUp: 1.15,
  farSeconds: 2,
  nearShare: 0.95,
  nearUp: 1.05,
  nearSeconds: 4,
  // Filling again at the same place (within sameShare) doubles the wait near it, up to
  // mostNearSeconds: a step that does not pass is tried less often (seen: up to 25, a freeze,
  // down, and up again 30 s later).
  sameShare: 0.1,
  mostNearSeconds: 60,
  // A cut within this many seconds of the last is the same fall: the room stays the more of the
  // two, as the later second is what trickled through the fall (seen on 4G: 12.4,
  // then 2.1 took its place, and from 2.3 the way up was quick again — to the next fall at 10.75).
  fallSeconds: 5,
  // A deep cut fallSeconds to fallWindowSeconds after the last deep one is a path that keeps
  // falling: for cautiousSeconds the way up is in small steps only (seen: falls at 18, 16, 12,
  // 11 and 8 Mbit/s in 3 minutes, each after a quick way up).
  fallWindowSeconds: 120,
  cautiousSeconds: 60,
  // A new connection of the tab this soon after the last request starts no higher than it: a page
  // that connects again after its path fell asked 6 Mbit/s of a path that had held under 3 (the station's
  // reconnectMemory).
  reconnectMemoryMs: 120_000,
  // The encoder's share over the request, learnt from calm seconds over ~10 s, within these
  // (seen: 10-15 %, up to 35 % for a second or two).
  overSmoothing: 0.1,
  overMost: 1.35,
} as const

export interface BitrateState {
  target: number
  // The path's most (the relay's under the station's).
  most: number
  // In the player's own network the round trip is no sign of a queue.
  lan?: boolean
  // What came the last time the path filled: its room, as far as known.
  estimate?: number
  // Calm seconds since the last step, and seconds left without one after a cut.
  calm: number
  rest: number
  // How long a step near the estimate waits (BITRATE.nearSeconds, doubled at each fill there).
  nearWait?: number
  // The least round trip seen, slowly let go of.
  leastRtt?: number
  // What comes for each kbit/s asked on a calm second.
  over?: number
  // What came the second before.
  lastKbps?: number
  // Seconds since the last cut and since the last deep one; seconds left of small steps only.
  sinceCut?: number
  sinceFall?: number
  cautious?: number
}

// startBitrate is a new connection's state; last is the bitrate the tab asked for lately, under
// which it starts (BITRATE.reconnectMemoryMs).
export function startBitrate(path: ConnectionPath, last?: number): BitrateState {
  const state: BitrateState =
    path === 'relay'
      ? { target: BITRATE.relayStart, most: BITRATE.relayMost, calm: 0, rest: 0 }
      : path === 'lan'
        ? { target: BITRATE.lanStart, most: BITRATE.most, lan: true, calm: 0, rest: 0 }
        : { target: BITRATE.directStart, most: BITRATE.most, calm: 0, rest: 0 }
  if (last === undefined) return state
  return { ...state, target: Math.min(state.target, stepped(state, last, Math.floor)) }
}

// Down to a step below and up to a step above: a change is never rounded away.
const stepped = (state: BitrateState, kbps: number, round: (steps: number) => number) =>
  Math.min(state.most, Math.max(BITRATE.least, round(kbps / BITRATE.step) * BITRATE.step))

// What fills the path this second, and how hard to drain it; undefined when nothing does.
function filling(state: BitrateState, sample: StreamSample, queueMs: number | undefined): 'fill' | 'deep' | undefined {
  const sent = sample.lostNow + sample.receivedNow
  const lossy = sample.lostNow > sent * BITRATE.lossShare
  if (sample.lostNow > sent * BITRATE.heavyLossShare) return 'deep'
  if (queueMs !== undefined) {
    if (queueMs >= BITRATE.deepQueueMs) return 'deep'
    if (queueMs >= BITRATE.queueMs || (lossy && queueMs >= BITRATE.lossQueueMs)) return 'fill'
    return undefined
  }
  // No frames' timing: the round trip, coarser.
  const rtt = sample.rttMs
  const least = state.leastRtt
  if (state.lan || rtt === undefined || least === undefined) return lossy ? 'fill' : undefined
  return rtt > Math.max(least * BITRATE.queueRtts, least + BITRATE.rttRiseMs) || lossy ? 'fill' : undefined
}

// downShare is how far under what came a cut asks: by the queue, harder for a deep one or heavy
// loss; a queue the round trip told of, in between.
function downShare(queueMs: number | undefined, deep: boolean): number {
  if (deep && queueMs !== undefined && queueMs >= BITRATE.deepQueueMs) {
    return Math.min(BITRATE.deepDown, Math.max(BITRATE.drainLeast, 1 - queueMs / BITRATE.drainMs))
  }
  if (deep) return BITRATE.deepDown
  if (queueMs === undefined) return BITRATE.blindDown
  return queueMs >= BITRATE.midQueueMs ? BITRATE.midDown : BITRATE.down
}

// cutAt asks under what came, the path's room for now, and rests; filling there again doubles
// the wait of the steps near it — not at the least, where no step was tried: a bad start filled
// at 1 Mbit/s five times, and the doubled wait held it there 87 s after the path was calm.
// A cut soon after the last is the same fall: the room stays the more of the
// two. A deep cut after another fall a while ago leaves the way up to small steps.
function cutAt(state: BitrateState, came: number, share: number, deep: boolean): BitrateState {
  const target = Math.min(state.target, stepped(state, (came / (state.over ?? 1)) * share, Math.floor))
  const since = state.sinceFall
  const again = deep && since !== undefined && since >= BITRATE.fallSeconds && since < BITRATE.fallWindowSeconds
  const fall = {
    sinceCut: 0,
    sinceFall: deep ? 0 : since,
    cautious: again ? BITRATE.cautiousSeconds : state.cautious,
  }
  if (state.sinceCut !== undefined && state.sinceCut < BITRATE.fallSeconds) {
    const estimate = Math.max(state.estimate ?? came, came)
    return {
      ...state,
      ...fall,
      target,
      estimate,
      nearWait: state.nearWait ?? BITRATE.nearSeconds,
      calm: 0,
      rest: BITRATE.restSeconds,
    }
  }
  const same =
    state.target > BITRATE.least &&
    state.estimate !== undefined &&
    Math.abs(came - state.estimate) <= state.estimate * BITRATE.sameShare
  const nearWait = same
    ? Math.min(BITRATE.mostNearSeconds, (state.nearWait ?? BITRATE.nearSeconds) * 2)
    : BITRATE.nearSeconds
  return { ...state, ...fall, target, estimate: came, nearWait, calm: 0, rest: BITRATE.restSeconds }
}

// What the path carried: the more of this second and the last, so that one second of a gap —
// half a second without a packet, then the rest — is not taken for its room (a cut to 1 Mbit/s
// from 0.35 of a 9 Mbit/s path, seen on 4G); within what was asked. Under a deep
// queue this second alone: a gap leaves no queue behind, a path that fell does, and the second
// before it was the fall's own — the cut that it held back came a second later, and the stream
// stayed over the path 2.0-2.5 s (cliff 25 -> 3). And not within what was asked:
// a standing queue comes at the path's rate whatever is asked now, 5.6 Mbit/s of a 6 Mbit/s path
// after a cut to 3.25 (bufferbloat); the cut only ever lowers the target.
const cameOf = (state: BitrateState, kbps: number, deep = false) =>
  deep ? kbps : Math.min(Math.max(kbps, state.lastKbps ?? 0), state.target * (state.over ?? 1))

// atQueue cuts as soon as the frames show a queue, between the seconds: at a second's
// pace the queue was 89-248 ms by the time it was seen, and each such cut came with a freeze
// (22:55-22:56). Undefined when there is nothing to cut: no queue, a cut resting, a shallow
// queue while the stream uses little of what it was given.
export function atQueue(state: BitrateState, queueMs: number): BitrateState | undefined {
  if (state.rest > 0 || queueMs < BITRATE.queueMs || state.lastKbps === undefined) return undefined
  if (state.lastKbps < state.target * BITRATE.stallShare) return undefined
  const deep = queueMs >= BITRATE.deepQueueMs
  if (!deep && state.lastKbps < state.target * 0.8) return undefined
  return cutAt(state, cameOf(state, state.lastKbps), downShare(queueMs, deep), deep)
}

// The station's brake cuts its encoder to this share of what the path delivered
// (station-node pkg/wrtc/brake.go, brakeTo).
const BRAKE_SHARE = 0.8

// atBrake takes the station's brake as a deep cut of the page's own: the station saw the path fall
// by the browser's transport feedback, and under its brake the frames come on time — the page
// does not see the fall and kept asking 6 Mbit/s of a path of 3 (bench 2026-12-17, cliff).
// Undefined when the page asks no more than that already.
export function atBrake(state: BitrateState, kbps: number): BitrateState | undefined {
  if (!(kbps > 0) || kbps >= state.target) return undefined
  // The steps near the estimate wait as long as before: the station's brake is no fill of the
  // page's own there, and a doubled wait held the page at 2.5 Mbit/s 16 s longer than the base
  // after the path came back (bench 2026-12-17, cliff).
  const cut = cutAt({ ...state, over: undefined }, kbps / BRAKE_SHARE, BRAKE_SHARE, true)
  return { ...cut, nearWait: state.nearWait }
}

// parseBrake reads the station's {"type":"brake","kbps":N}; undefined for any other message.
export function parseBrake(data: unknown): number | undefined {
  if (typeof data !== 'string') return undefined
  try {
    const msg = JSON.parse(data) as { type?: unknown; kbps?: unknown }
    return msg.type === 'brake' && typeof msg.kbps === 'number' && msg.kbps > 0 ? msg.kbps : undefined
  } catch {
    return undefined
  }
}

// nextBitrate takes one second of the stream and the queue at its end (FrameDelay) and gives the
// state for the next.
export function nextBitrate(state: BitrateState, sample: StreamSample, queueMs?: number): BitrateState {
  const older = (s?: number) => (s === undefined ? undefined : s + 1)
  const aged = {
    ...state,
    sinceCut: older(state.sinceCut),
    sinceFall: older(state.sinceFall),
    cautious: state.cautious ? state.cautious - 1 : state.cautious,
  }
  return { ...judge(aged, sample, queueMs), lastKbps: sample.kbps }
}

function judge(state: BitrateState, sample: StreamSample, queueMs?: number): BitrateState {
  const rtt = sample.rttMs
  const leastRtt =
    rtt === undefined
      ? state.leastRtt
      : Math.min(rtt, state.leastRtt === undefined ? rtt : state.leastRtt + BITRATE.rttDriftMs)
  state = { ...state, leastRtt }
  const fill = filling(state, sample, queueMs)
  // No frame decoded and nothing filling: a loading game or a still picture, nothing to judge.
  if (streamDelay(sample) === undefined && fill === undefined) return state

  if (fill) {
    const losing = sample.lostNow > (sample.lostNow + sample.receivedNow) * BITRATE.lossShare
    // A shallow queue while the stream uses little of what it was given and loses nothing is not
    // its own: a loading game or a still picture beside other traffic (the saves going down at
    // the start, 64 ms). A cut would send no less, and the path's room is not in
    // that second. A deep one is a path that fell (822 ms).
    if (fill !== 'deep' && sample.kbps < state.target * 0.8 && !losing)
      return { ...state, calm: 0, rest: Math.max(0, state.rest - 1) }
    // Right after a stop, a queue without loss is the burst behind it.
    if (!losing && state.lastKbps !== undefined && state.lastKbps < state.target * BITRATE.stallShare) {
      return { ...state, calm: 0, rest: Math.max(0, state.rest - 1) }
    }
    // From what came: the path carried that much, however little, once packets are lost — a path
    // that fell from 17 to 2 Mbit/s was asked 10.7 then 7 from the request, and the connection
    // dropped.
    // A deep queue, not heavy loss alone, tells a fall from a gap: the gap of 22:56:22 lost 26 %.
    const fell = queueMs !== undefined && queueMs >= BITRATE.deepQueueMs
    const cut = cutAt(state, cameOf(state, sample.kbps, fell), downShare(queueMs, fill === 'deep'), fill === 'deep')
    // After a cut its effect shows before the next, unless the path fell far under it.
    if (state.rest > 0 && cut.target >= state.target * BITRATE.fallShare)
      return { ...state, calm: 0, rest: state.rest - 1 }
    return cut
  }

  // Frames come and none is decoded: no step up. A path that holds no whole frame is cut above,
  // by its loss or its round trip — judged on the decoder, a 4G path that fell under 3 Mbit/s
  // kept 3 and then 6 asked for 90 s of black; a decoder lost is no path to fill.
  if (sample.decodedNow === 0 && sample.receivedNow > 0) return state
  if (state.rest > 0) return { ...state, calm: 0, rest: state.rest - 1 }
  // The encoder's share over the request, over the station's least only: under it the station
  // sends what it sends whatever is asked.
  if (state.target >= BITRATE.stationLeast && sample.kbps >= state.target * 0.8) {
    const now = Math.min(BITRATE.overMost, Math.max(1, sample.kbps / state.target))
    state = { ...state, over: state.over === undefined ? now : state.over + (now - state.over) * BITRATE.overSmoothing }
  }
  const calm = state.calm + 1
  // The request just under where the path filled: up to it quickly, over it in small steps that
  // wait longer each time the path fills there again; in small steps only while the path keeps
  // falling.
  const under = state.estimate === undefined ? undefined : (state.estimate * BITRATE.nearShare) / (state.over ?? 1)
  const near = under !== undefined && state.target >= under - BITRATE.step
  const small = near || (state.cautious ?? 0) > 0
  const wait = near ? (state.nearWait ?? BITRATE.nearSeconds) : small ? BITRATE.nearSeconds : BITRATE.farSeconds
  if (calm < wait) return { ...state, calm }
  // A stream that does not use what it was given gets no more: a still picture, or the
  // station's own most.
  if (sample.kbps < state.target * 0.8) return { ...state, calm: 0 }
  const far = state.target * BITRATE.farUp
  const up = small
    ? stepped(state, state.target * BITRATE.nearUp, Math.ceil)
    : under !== undefined && far > under
      ? stepped(state, under, Math.floor)
      : stepped(state, far, Math.ceil)
  const target = Math.max(state.target, up)
  // Calm well over where the path last filled: that room is gone, and the way up is quick again
  // until the path fills anew. Raising it a little each step kept the steps near it, 5 % each 4 s:
  // 3 to 16.7 Mbit/s took 6 minutes.
  if (state.estimate !== undefined && sample.kbps > state.estimate * (1 + BITRATE.sameShare)) {
    return { ...state, target, estimate: undefined, nearWait: undefined, calm: 0 }
  }
  return { ...state, target, calm: 0 }
}

// bitrateMessage asks the station for the bitrate; full keeps the session's frame rate down to
// the station's least instead of up from twice it, low keeps the low rate at
// any bitrate (the TV app).
export function bitrateMessage(kbps: number, fps?: 'full' | 'low'): string {
  return JSON.stringify(fps ? { type: 'bitrate', kbps, fps } : { type: 'bitrate', kbps })
}
