import { RECONNECT_WINDOW_MS } from '@/shared/config'
import { preferCodec, sendAudioBack } from './answerTweaks'
import { portGuesser } from './portGuess'
import {
  StartError,
  type EndReason,
  type PeerLike,
  type SessionDeps,
  type SessionState,
  type SocketLike,
} from './sessionTypes'
import { answerMessage, candidateMessage, closeAction, handshake, parseIncoming, type WireMessage } from './signaling'
import { checkConnection, startGame, type StartSession } from './stationStart'

export { StartError } from './sessionTypes'
export type {
  EndReason,
  GivenKeys,
  PeerLike,
  SessionDeps,
  SessionState,
  SocketLike,
  StartState,
  StationFacts,
  StoredSession,
} from './sessionTypes'

const RETRY_DELAYS_MS = [500, 1000, 2000, 4000, 8000]

// PlaySession drives one game session from the player's side: it binds the session with
// POST /play, connects the signaling WebSocket, answers the station's offer and reconnects
// with the same session when the connection breaks.

export class PlaySession {
  private readonly deps: SessionDeps
  private readonly gameId: string
  private readonly now: () => number
  private sessionId = ''
  private socket: SocketLike | null = null
  private peer: PeerLike | null = null
  // Candidates that arrive before the offer of their connection was applied.
  private pending: RTCIceCandidateInit[] = []
  private remoteSet = false
  private attempt = 0
  private disconnectedAt = 0
  private loginRefreshed = false
  private timer: ReturnType<typeof setTimeout> | null = null
  private stopped = false
  state: SessionState = { phase: 'binding' }
  // What of the session the start of the game on the station reaches (stationStart.ts).
  private readonly startSession: StartSession

  constructor(gameId: string, deps: SessionDeps) {
    this.gameId = gameId
    this.deps = deps
    this.now = deps.now ?? Date.now
    this.startSession = {
      keys: deps.keys,
      clearStore: () => this.deps.store.clear(),
      end: (reason, message) => this.end(reason, message),
    }
  }

  async start(): Promise<void> {
    const stored = this.deps.store.load()
    if (stored && stored.gameId === this.gameId && this.now() - stored.at < RECONNECT_WINDOW_MS) {
      this.sessionId = stored.sessionId
      this.remember()
    } else if (this.deps.mayBind === false) {
      this.end('restart')
      return
    } else {
      this.setState({ phase: 'binding' })
      try {
        this.sessionId = await this.deps.bind()
      } catch (err) {
        if (!this.stopped)
          this.end(
            'error',
            err instanceof Error ? err.message : String(err),
            err instanceof StartError ? err.title : '',
          )
        return
      }
      // Bound even if the page has left meanwhile: the station now holds a slot for this
      // session, so the next visit must resume it rather than bind a second one.
      this.remember()
      if (this.stopped) return
    }
    this.connect()
  }

  // leave closes the connection but keeps the session: the station pauses it and the player
  // may come back within 5 minutes. A session that has ended is not kept: "Start again" leaves
  // it on the way to a new one, which would otherwise resume the dead one and end again.
  leave(): void {
    const ended = this.state.phase === 'ended'
    this.stopped = true
    this.clearTimer()
    if (!ended) this.remember()
    this.closeConnection()
  }

  // finish ends a session whose game the player closed: there is nothing left to come back to.
  finish(): void {
    if (this.state.phase === 'ended') return
    this.deps.store.clear()
    this.end('restart')
  }

  // restartStream drops the connection and connects again, as after a drop: the station keeps the
  // game, the new connection brings a new decoder.
  restartStream(): void {
    if (this.stopped || this.state.phase !== 'streaming') return
    this.scheduleReconnect()
  }

  private connect(): void {
    if (this.stopped) return
    this.closeConnection()
    this.pending = []
    if (this.state.phase !== 'reconnecting') this.setState({ phase: 'connecting' })

    const socket = this.deps.openSocket()
    this.socket = socket
    socket.onopen = () => this.send(handshake(this.sessionId))
    socket.onmessage = (ev) => {
      if (socket === this.socket) void this.onMessage(String(ev.data))
    }
    socket.onclose = (ev) => {
      if (socket === this.socket) this.onClose(ev.code, ev.reason)
    }
  }

  private async onMessage(raw: string): Promise<void> {
    let msg
    try {
      msg = parseIncoming(raw)
    } catch {
      return
    }
    if (msg.kind === 'offer') {
      await this.answer(msg.sdp, msg.stationCert)
    } else if (msg.kind === 'candidate') {
      if (this.peer && this.remoteSet) {
        await this.peer.addIceCandidate(msg.candidate).catch(() => {})
      } else {
        this.pending.push(msg.candidate)
      }
    }
  }

  // Every connection of the session gets a new offer, so it gets a new peer.
  private async answer(sdp: string, stationCert: string): Promise<void> {
    this.closePeer()
    const peer = this.deps.createPeer()
    this.peer = peer
    const guess = portGuesser()
    peer.onicecandidate = (ev) => {
      // A null candidate ends gathering; the station does not need it.
      if (!ev.candidate || peer !== this.peer) return
      const init = ev.candidate.toJSON()
      this.send(candidateMessage(init))
      for (const g of guess(init)) this.send(candidateMessage(g))
    }
    // Only the current connection of a live session feeds the page: a connection left behind
    // (a reconnect, or React mounting the page twice) may deliver its tracks later and would
    // take the place of the live ones.
    const current = () => peer === this.peer && !this.stopped
    peer.ontrack = (ev) => {
      if (current()) this.deps.onTrack(ev.track)
    }
    let identityChannel: (ch: RTCDataChannel) => void = () => {}
    const identity = new Promise<RTCDataChannel>((resolve) => (identityChannel = resolve))
    let keysChannel: (ch: RTCDataChannel) => void = () => {}
    const keys = new Promise<RTCDataChannel>((resolve) => (keysChannel = resolve))
    peer.ondatachannel = (ev) => {
      if (!current()) return
      if (ev.channel.label === 'input') this.deps.onInputChannel(ev.channel)
      if (ev.channel.label === 'pad') this.deps.onPadChannel?.(ev.channel)
      if (ev.channel.label === 'identity') identityChannel(ev.channel)
      if (ev.channel.label === 'keys') keysChannel(ev.channel)
    }
    this.deps.keys?.onStart(null)
    peer.onconnectionstatechange = () => {
      if (peer !== this.peer) return
      if (peer.connectionState === 'connected') {
        this.attempt = 0
        this.disconnectedAt = 0
        this.loginRefreshed = false
        this.setState({ phase: 'streaming' })
      } else if (peer.connectionState === 'failed') {
        // The hub pauses the session too; a new socket brings a new offer.
        this.scheduleReconnect()
      }
    }

    try {
      await peer.setRemoteDescription({ type: 'offer', sdp })
      this.remoteSet = true
      const codec = await this.deps.preferCodec?.()
      if (codec) preferCodec(peer, codec)
      if (this.deps.sendAudio?.()) sendAudioBack(peer)
      for (const c of this.pending.splice(0)) await peer.addIceCandidate(c).catch(() => {})
      const answer = await peer.createAnswer()
      await peer.setLocalDescription(answer)
      this.send(answerMessage(answer.sdp ?? ''))
      const trust = checkConnection(this.deps.trust, stationCert, sdp, answer.sdp ?? '', identity, current)
      startGame(this.startSession, keys, trust, current)
    } catch (err) {
      this.end('error', err instanceof Error ? err.message : String(err))
    }
  }

  private onClose(code: number, reason: string): void {
    this.socket = null
    if (this.stopped) return
    switch (closeAction(code)) {
      case 'restart':
        this.deps.store.clear()
        this.end('restart')
        return
      case 'login':
        // The access token may only have expired: refresh once and connect again.
        if (this.loginRefreshed) {
          this.end('login')
          return
        }
        this.loginRefreshed = true
        void this.deps.refreshLogin().then((ok) => (ok ? this.connect() : this.end('login')))
        return
      case 'blocked':
        this.end('blocked')
        return
      case 'invalid':
        this.end('error', `the gateway rejected a message (${reason || code})`)
        return
      case 'retry':
      case 'reconnect':
        this.scheduleReconnect()
    }
  }

  private scheduleReconnect(): void {
    if (this.stopped || this.timer) return
    this.disconnectedAt ||= this.now()
    if (this.now() - this.disconnectedAt >= RECONNECT_WINDOW_MS) {
      this.deps.store.clear()
      this.end('restart')
      return
    }
    this.attempt++
    this.setState({ phase: 'reconnecting', attempt: this.attempt })
    this.closeConnection()
    const delay = RETRY_DELAYS_MS[Math.min(this.attempt - 1, RETRY_DELAYS_MS.length - 1)]
    this.timer = setTimeout(() => {
      this.timer = null
      this.connect()
    }, delay)
  }

  private send(msg: WireMessage): void {
    this.socket?.send(JSON.stringify(msg))
  }

  private remember(): void {
    if (this.sessionId) this.deps.store.save({ sessionId: this.sessionId, gameId: this.gameId, at: this.now() })
  }

  private end(reason: EndReason, message?: string, title = ''): void {
    this.stopped = true
    this.clearTimer()
    this.closeConnection()
    this.setState({ phase: 'ended', reason, message, ...(title ? { title } : {}) })
  }

  private closeConnection(): void {
    const socket = this.socket
    this.socket = null
    socket?.close(1000)
    this.closePeer()
  }

  private closePeer(): void {
    this.peer?.close()
    this.peer = null
    this.remoteSet = false
    this.deps.onInputChannel(null)
    this.deps.onPadChannel?.(null)
  }

  private clearTimer(): void {
    if (this.timer) clearTimeout(this.timer)
    this.timer = null
  }

  private setState(state: SessionState): void {
    this.state = state
    this.deps.onState(state)
  }
}
