import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { ApiError, refreshSession } from '../api/client'
import { demoApi } from '../api/demo'
import { gamesApi } from '../api/games'
import { atBrake, atQueue, bitrateMessage, nextBitrate, parseBrake, startBitrate, type BitrateState } from './bitrate'
import { fpsChoice, type FrameRate } from './frameRate'
import { loadResolution, screenPixels, screenToSend } from './resolution'
import { fixedStream, kbpsAt, pathAsked } from './ladder'
import { findPlayerPad, gamepadIds, startGamepadLoop, type PadHandoff } from './gamepad'
import { iceSource, toIceServers } from './ice'
import { watchFrames, type FrameTiming } from './frames'
import { applyLatency, bufferMs, latencyMessage, type BufferTarget } from './latency'
import { demoSessionStore, lastBitrate, sessionStore } from './resume'
import { lateMessage, readSample, statsMessage, type StreamSample } from './sample'
import { parseRumble, playRumble } from './rumble'
import { touchPad } from './touch/pad'
import { parseCursor, type CursorMessage } from './cursor'
import { textMessage } from './text'
import { micAsked } from './microphone'
import { PlaySession, StartError, type PeerLike, type SessionState, type SocketLike, type StartState } from './session'
import type { TrustResult } from './stationTrust'
import { OWNER_KEY } from '../config'
import { onTvApp } from '../tvApp'
import { decodesAv1InHardware, preferredCodec } from './codec'
import { siteIsStale } from './siteVersion'
import { keepSteamSignIn, startKeys } from '../keys/useKeys'
import type { OlderCopy } from '../keys/sessionKeys'

// OlderCopyQuestion asks the player whether to play with a copy of their saved games older than
// the one this browser last saw.
export interface OlderCopyQuestion {
  copy: OlderCopy
  answer: (play: boolean) => void
}

// UntrustedQuestion asks the player whether to play their Steam on a home PC the owner has not
// marked trusted: the sign-in is not kept there, Steam asks for it and signs out at the end.
export interface UntrustedQuestion {
  answer: (play: boolean) => void
}

// BusyQuestion asks a player still in a session of another game whether to end it and start this
// one: a player has one session at a time, and a left one waits 5 minutes for them.
export interface BusyQuestion {
  current: { gameId: string; name: string }
  answer: (end: boolean) => void
}

export class BusyKept extends Error {
  constructor(name: string) {
    super(name ? `You are still playing ${name}.` : 'You are still in another game.')
    this.name = 'BusyKept'
  }
}

class UntrustedRefused extends Error {
  constructor() {
    super('You chose not to sign in to Steam on this server.')
    this.name = 'UntrustedRefused'
  }
}

// ask shows a question until the player answers it.
function ask<Q extends { answer: (play: boolean) => void }>(
  show: (q: Q | null) => void,
  question: Omit<Q, 'answer'>,
): Promise<boolean> {
  return new Promise((resolve) =>
    show({
      ...question,
      answer: (play: boolean) => {
        show(null)
        resolve(play)
      },
    } as Q),
  )
}

// bindError turns a failed POST /play into words for the player, with a heading of its own where
// the failure has one.
export function bindError(err: unknown): Error {
  if (err instanceof ApiError) {
    // The steam mode's refusals, told apart by the hub's codes.
    if (err.serviceCode === 'API-021')
      return new StartError('Steam is not linked', 'Link your Steam account on the account page to play.')
    if (err.serviceCode === 'API-022')
      return new StartError(
        'Your Steam games are hidden',
        'Your Steam profile hides your games. Set “Game details” to Public on Steam, then try again.',
      )
    if (err.serviceCode === 'API-023')
      return new StartError('Not in your Steam library', 'Your Steam account does not own this game.')
    // The home PC is still downloading its Steam client: the next try may work.
    if (err.serviceCode === 'API-024')
      return new StartError('Steam is getting ready', 'The server is getting Steam ready. Try again in a few minutes.')
    if (err.status === 401) return new StartError('Your login has expired', 'Log in again to play.')
    if (err.status === 403) return new StartError('Not allowed to play', 'This account cannot play right now.')
    if (err.status === 404) return new StartError('This game is gone', 'This game is no longer in the library.')
    // One session per player: the other game ends 5 minutes after its page is left.
    if (err.serviceCode === 'API-018')
      return new StartError(
        'Still in another game',
        'You are still in another game. Leave it, or wait 5 minutes for it to end.',
      )
    if (err.serviceCode === 'DEMO-001' || err.serviceCode === 'DEMO-005')
      return new StartError('Demo unavailable', 'The demo is unavailable right now. Try again in a few minutes.')
    if (err.serviceCode === 'DEMO-004')
      return new StartError('Too many demo sessions', 'Too many demo sessions from your network. Wait a minute.')
    if (err.serviceCode === 'DEMO-002')
      return new StartError(
        'The demo is busy',
        'Someone is playing the demo right now. Demo sessions last up to 5 minutes — try again shortly.',
      )
    // 503: every PC with the game is off or busy.
    if (err.status === 503)
      return new StartError(
        'Every server is busy',
        'Every server with this game is busy or offline. Try again in a few minutes.',
      )
  }
  return new Error('The game could not be started. Try again in a moment.')
}

// One POST /play per game at a time: a page that mounts twice (React's StrictMode, a quick
// leave and return) would otherwise bind two sessions, and the station refuses the second
// while the first holds the slot.
const binding = new Map<string, Promise<string>>()

const isBusy = (err: unknown) => err instanceof ApiError && err.serviceCode === 'API-018'

// bindOrEnd binds the game; a player still in another game is asked whether to end it, and on yes
// it is ended and the game bound again. The other game's saves reach the server before
// this one opens them (keys/sessionKeys — awaitLastCopy).
export async function bindOrEnd(bind: () => Promise<string>, show: (q: BusyQuestion | null) => void): Promise<string> {
  try {
    return await bind()
  } catch (err) {
    if (!isBusy(err)) throw err
  }
  const current = await gamesApi.current().catch(() => null)
  // It ended meanwhile.
  if (!current) return bind()
  const name = await gamesApi
    .get(current.gameId)
    .then((a) => a.game.name)
    .catch(() => '')
  if (!(await ask<BusyQuestion>(show, { current: { gameId: current.gameId, name } }))) throw new BusyKept(name)
  // The answer may not come back (the connection dropped while the station stopped the game): the
  // game is bound once the server no longer has the other one.
  await gamesApi.endPlay(current.gameId).catch((err: unknown) => untilEnded(current.gameId, err))
  return bind()
}

// How long and how often the page looks whether the other game has ended; a station stops a game
// and sends its saves in some ten seconds.
const ENDED_WAIT_MS = 30_000
const ENDED_LOOK_MS = 1_000

// untilEnded waits until the player's game is no longer gameId; still there after ENDED_WAIT_MS,
// the error of its end is thrown.
async function untilEnded(gameId: string, err: unknown): Promise<void> {
  for (let waited = 0; waited < ENDED_WAIT_MS; waited += ENDED_LOOK_MS) {
    const current = await gamesApi.current().catch(() => undefined)
    if (current === null || (current && current.gameId !== gameId)) return
    await new Promise((resolve) => setTimeout(resolve, ENDED_LOOK_MS))
  }
  throw err
}

function bindOnce(gameId: string, bind: () => Promise<string>): Promise<string> {
  let pending = binding.get(gameId)
  if (!pending) {
    pending = bind().finally(() => binding.delete(gameId))
    binding.set(gameId, pending)
  }
  return pending
}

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

// usePlaySession runs the session of one game for the page: the media stream to show, the
// session state, and the gamepad feeding the station's input channel.
// statsToStation: the second of the stream also goes to the station's log, for measuring; only
// while the player has the stats open, so a game without it sends nothing of the kind.
// handoff: the page may take the pad from the game (a held Start opens the stream's controls).
export function usePlaySession(
  gameId: string,
  attempt: number,
  frameRate: FrameRate,
  video: RefObject<HTMLVideoElement | null>,
  statsToStation = false,
  handoff?: PadHandoff,
  mayBind = true,
  demo = false,
) {
  const [state, setState] = useState<SessionState>({ phase: 'binding' })
  const [stream] = useState(() => new MediaStream())
  const [peer, setPeer] = useState<RTCPeerConnection | null>(null)
  const [pad, setPad] = useState<Gamepad | null>(null)
  // Whether the connection's station is the one the owner certified.
  const [trust, setTrust] = useState<TrustResult | null>(null)
  // Where the station's start of the game is, and a question about an older copy.
  const [start, setStart] = useState<StartState | null>(null)
  const [older, setOlder] = useState<OlderCopyQuestion | null>(null)
  // saving: the start waits for the last game's copy to reach the hub.
  const [saving, setSaving] = useState(false)
  const [untrusted, setUntrusted] = useState<UntrustedQuestion | null>(null)
  const [busy, setBusy] = useState<BusyQuestion | null>(null)
  const channel = useRef<RTCDataChannel | null>(null)
  // The station's last brake, in kbit/s, not yet taken by the regulator.
  const stationBrake = useRef<number | undefined>(undefined)
  // The pad's state goes on the station's unordered channel without resends where it has one:
  // a lost packet on the reliable one held every later press back for a round trip.
  const padChannel = useRef<RTCDataChannel | null>(null)
  // The game's cursor as the station last told it; null without a pad channel.
  const cursor = useRef<CursorMessage | null>(null)
  const sent = useRef(0)
  const session = useRef<PlaySession | null>(null)
  // The codec asked for, null until the first answer asks the device whether it decodes AV1 in
  // hardware; AV1 gives way to the station's order for the rest of the page once a connection in
  // it decoded nothing.
  const codec = useRef<string | undefined | null>(null)
  const streamInfo = useRef<StreamStatus>({})
  const statsRef = useRef(statsToStation)
  useEffect(() => {
    statsRef.current = statsToStation
  }, [statsToStation])
  const frameRateRef = useRef(frameRate)
  useEffect(() => {
    frameRateRef.current = frameRate
  }, [frameRate])

  // Once a second: what the browser tells of the stream, and the bitrate the station is asked
  // for after it. A new connection starts over, as its path may be another — but no
  // higher than the tab asked lately.
  useEffect(() => {
    if (!peer) return
    streamInfo.current = {}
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
      if (WATCHDOG && undecoded >= UNDECODED_SECONDS && (onTvApp() || codec.current)) {
        undecoded = 0
        if (sample.codec?.toUpperCase() === 'AV1') codec.current = undefined
        session.current?.restartStream()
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
      streamInfo.current = { sample, target, buffer, shown, pinnedMs }

      const ch = channel.current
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
      const braked = stationBrake.current
      stationBrake.current = undefined
      const queue = frames?.queueNow()
      const cut =
        (braked === undefined ? undefined : atBrake(bitrate, braked)) ??
        (queue === undefined ? undefined : atQueue(bitrate, queue))
      if (!cut) return
      bitrate = cut
      const ch = channel.current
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
  }, [peer, video])

  useEffect(() => {
    const loop = startGamepadLoop(
      (data) => {
        const pad = padChannel.current
        const ch = pad?.readyState === 'open' ? pad : channel.current
        if (!ch || ch.readyState !== 'open') return false
        ch.send(data)
        sent.current++
        return true
      },
      setPad,
      handoff,
    )

    // The relay's password is asked for before the first connection and again after each, so
    // a reconnect a day later still has a fresh one.
    const ice = iceSource(() => (demo ? demoApi.iceServers() : gamesApi.iceServers()).then(toIceServers))
    let memToken = ''

    const play = new PlaySession(gameId, {
      bind: () =>
        bindOnce(`${demo ? 'demo:' : ''}${gameId}`, async () => {
          // A tab from before a deploy reloads into the new site first.
          if (await siteIsStale()) {
            location.reload()
            return new Promise<string>(() => {})
          }
          const ids = gamepadIds(findPlayerPad(navigator.getGamepads())?.id ?? '')
          // The player's resolution as chosen when the game starts (resolution.ts).
          const [displayWidth, displayHeight] = screenToSend(...screenPixels(), loadResolution())
          const env = {
            platform: 'PLATFORM_WEB' as const,
            displayWidth,
            displayHeight,
            inputType: 'INPUT_GAMEPAD' as const,
            inputVendor: ids.vendor,
            inputProduct: ids.product,
          }
          try {
            if (demo) {
              const bound = await demoApi.play(gameId, env)
              memToken = bound.demoToken
              demoSessionStore.saveToken(bound.sessionId, gameId, bound.demoToken, bound.expiresAtMs)
              return bound.sessionId
            }
            return await bindOrEnd(async () => (await gamesApi.play(gameId, env)).sessionId, setBusy)
          } catch (err) {
            throw err instanceof BusyKept ? err : bindError(err)
          }
        }),
      // The DOM types declare richer handler signatures than the subset the session assigns.
      openSocket: () => {
        const wsProto = location.protocol === 'https:' ? 'wss' : 'ws'
        if (demo) {
          const token = demoSessionStore.load()?.demoToken || memToken
          return new WebSocket(
            `${wsProto}://${location.host}/demo/api/signaling?token=${encodeURIComponent(token)}`,
          ) as unknown as SocketLike
        }
        return new WebSocket(`${wsProto}://${location.host}/play`) as unknown as SocketLike
      },
      preferCodec: async () => {
        if (codec.current === null)
          codec.current = preferredCodec(onTvApp(), location.search, await decodesAv1InHardware())
        return codec.current
      },
      sendAudio: () => !demo && micAsked(location.search),
      createPeer: () => {
        const pc = new RTCPeerConnection({ iceServers: ice.current() })
        void ice.refresh()
        for (const t of stream.getTracks()) stream.removeTrack(t)
        setPeer(pc)
        return pc as unknown as PeerLike
      },
      refreshLogin: demo ? async () => false : refreshSession,
      onTrack: (track) => replaceTrack(stream, track),
      onInputChannel: (ch) => {
        channel.current = ch
        if (ch) {
          ch.onopen = () => loop.resend()
          ch.onmessage = (e) => {
            stationBrake.current = parseBrake(e.data) ?? stationBrake.current
          }
          loop.resend()
        }
      },
      onPadChannel: (ch) => {
        padChannel.current = ch
        cursor.current = null
        if (ch) {
          ch.onopen = () => loop.resend()
          // The game's rumble and its cursor come back on the same channel.
          ch.onmessage = (e) => {
            const msg = parseRumble(e.data)
            if (msg)
              playRumble(msg, findPlayerPad(navigator.getGamepads()) ?? touchPad(), streamInfo.current.sample?.rttMs)
            else cursor.current = parseCursor(e.data) ?? cursor.current
          }
          loop.resend()
        }
      },
      onState: setState,
      store: demo ? demoSessionStore : sessionStore,
      mayBind,
      trust: demo ? undefined : { ownerKey: OWNER_KEY, onResult: setTrust },
      keys: demo
        ? {
            prepare: async () => ({ message: { clean: true } }),
            onStart: setStart,
            keepSignIn: async () => {},
          }
        : {
            prepare: async (station) => {
              if (station.steam && !station.trusted && !(await ask<UntrustedQuestion>(setUntrusted, {})))
                throw new UntrustedRefused()
              try {
                return await startKeys(
                  (copy) => ask<OlderCopyQuestion>(setOlder, { copy }),
                  station.trusted,
                  () => setSaving(true),
                )
              } finally {
                setSaving(false)
              }
            },
            onStart: setStart,
            keepSignIn: keepSteamSignIn,
          },
    })
    session.current = play
    let left = false
    void ice.refresh().then(() => {
      if (!left) void play.start()
    })

    return () => {
      left = true
      loop.stop()
      play.leave()
      if (session.current === play) session.current = null
    }
  }, [gameId, attempt, stream, handoff, mayBind, demo])

  // For the stats overlay: whether the station's input channel is open and how many gamepad
  // states went through it.
  const inputStatus = useCallback(() => ({ channel: channel.current?.readyState ?? 'none', sent: sent.current }), [])

  const streamStatus = useCallback(() => streamInfo.current, [])

  // sendText asks the station to type the text into the game; false while the input
  // channel is not open.
  const sendText = useCallback((text: string) => {
    const ch = channel.current
    if (!ch || ch.readyState !== 'open') return false
    ch.send(textMessage(text))
    return true
  }, [])

  // sendInput gives the station a key or the mouse on the input channel (keyboard.ts); false while
  // the channel is not open.
  const sendInput = useCallback((data: string) => {
    const ch = channel.current
    if (!ch || ch.readyState !== 'open') return false
    ch.send(data)
    return true
  }, [])

  return {
    state,
    stream,
    peer,
    pad,
    trust,
    start,
    older,
    untrusted,
    busy,
    saving,
    inputStatus,
    streamStatus,
    sendText,
    sendInput,
    cursor,
  }
}

// replaceTrack puts the track of a new connection in place of the one of its kind before it.
// The stream outlives the connections of the page (a reconnect, "Start again"), and a video
// element shows the first video track it holds: an ended one shows black.
export function replaceTrack(stream: MediaStream, track: MediaStreamTrack): void {
  for (const old of stream.getTracks()) {
    if (old.kind === track.kind && old !== track) {
      stream.removeTrack(old)
      old.stop()
    }
  }
  if (!stream.getTracks().includes(track)) stream.addTrack(track)
}
