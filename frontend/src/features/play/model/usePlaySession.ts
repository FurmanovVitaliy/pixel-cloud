import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { keepSteamSignIn, startKeys } from '@/entities/keys'
import { refreshSession } from '@/shared/api/client'
import { demoApi } from '@/shared/api/demo'
import { gamesApi } from '@/shared/api/games'
import { OWNER_KEY } from '@/shared/config'
import { onTvApp } from '@/shared/lib/tvApp'
import { findPlayerPad, gamepadIds, startGamepadLoop, type PadHandoff } from '@/shared/pad/gamepad'
import { touchPad } from '@/shared/pad/touchPad'
import { parseCursor, type CursorMessage } from '../input/cursor'
import { micAsked } from '../input/microphone'
import { parseRumble, playRumble } from '../input/rumble'
import { textMessage } from '../input/text'
import { parseBrake } from '../rate/bitrate'
import type { FrameRate } from '../rate/frameRate'
import { loadResolution, screenPixels, screenToSend } from '../rate/resolution'
import { decodesAv1InHardware, preferredCodec } from '../session/codec'
import { iceSource, toIceServers } from '../session/ice'
import { demoSessionStore, sessionStore } from '../session/resume'
import { PlaySession, type PeerLike, type SessionState, type SocketLike, type StartState } from '../session/session'
import { siteIsStale } from '../session/siteVersion'
import type { TrustResult } from '../session/stationTrust'
import { bindError, bindOnce, bindOrEnd, endGame } from './bind'
import {
  ask,
  BusyKept,
  UntrustedRefused,
  type BusyQuestion,
  type OlderCopyQuestion,
  type UntrustedQuestion,
} from './questions'
import { useStreamRate, type StreamStatus } from './useStreamRate'

// usePlaySession runs the session of one game for the page: the media stream to show, the
// session state, and the gamepad feeding the station's input channel.
// statsToStation: the second of the stream also goes to the station's log, for measuring; only
// while the player has the stats open, so a game without it sends nothing of the kind.
// handoff: the page may take the pad from the game (a held Start opens the session's menu).
// ready: the player's saved games are open in this tab; the session waits for them.
export function usePlaySession(
  gameId: string,
  attempt: number,
  frameRate: FrameRate,
  video: RefObject<HTMLVideoElement | null>,
  statsToStation = false,
  handoff?: PadHandoff,
  mayBind = true,
  demo = false,
  ready = true,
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
  // "Start again": the end of the session before does not stay on the screen until the first answer.
  const [stateOf, setStateOf] = useState(attempt)
  if (stateOf !== attempt) {
    setStateOf(attempt)
    setState({ phase: 'binding' })
    setStart(null)
  }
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

  useStreamRate({ peer, video, channel, stationBrake, streamInfo, statsRef, frameRateRef, codec, session })

  useEffect(() => {
    if (!ready) return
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
  }, [gameId, attempt, stream, handoff, mayBind, demo, ready])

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

  // endSession closes the player's game on the server for good; it fails when the server still has it.
  const endSession = useCallback(async () => {
    await endGame(gameId)
    session.current?.finish()
  }, [gameId])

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
    endSession,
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
