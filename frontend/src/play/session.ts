import { RECONNECT_WINDOW_MS } from '../config'
import { preferFirst } from './codec'
import { portGuesser } from './portGuess'
import { answerMessage, candidateMessage, closeAction, handshake, parseIncoming, type WireMessage } from './signaling'
import { askStation, checkStation, type CheckInput, type TrustResult } from './stationTrust'

export type EndReason =
  | 'restart' // the session is gone (expired, game closed, station lost): start a new one
  | 'login' // the login expired or was revoked
  | 'blocked' // the account is blocked
  | 'error' // anything else; message says what

export type SessionState =
  | { phase: 'binding' }
  | { phase: 'connecting' }
  | { phase: 'streaming' }
  | { phase: 'reconnecting'; attempt: number }
  // title: the failure's own heading for the player, such as a busy demo; none for the reason's own.
  | { phase: 'ended'; reason: EndReason; message?: string; title?: string }

// The subset of WebSocket and RTCPeerConnection the session uses, so tests can fake them.
export interface SocketLike {
  onopen: (() => void) | null
  onmessage: ((ev: { data: unknown }) => void) | null
  onclose: ((ev: { code: number; reason: string }) => void) | null
  send(data: string): void
  close(code?: number): void
}

// Where the station's start of the game is: it waits for the keys of the player's data,
// opens the data and starts the game, then runs it. A station that did not pass the check runs a
// clean profile, without the player's data.
export type StartState = 'waiting' | 'starting' | 'running'

export interface PeerLike {
  onicecandidate: ((ev: { candidate: RTCIceCandidate | null }) => void) | null
  ontrack: ((ev: { track: MediaStreamTrack }) => void) | null
  ondatachannel: ((ev: { channel: RTCDataChannel }) => void) | null
  onconnectionstatechange: (() => void) | null
  connectionState: RTCPeerConnectionState
  setRemoteDescription(desc: RTCSessionDescriptionInit): Promise<void>
  createAnswer(): Promise<RTCSessionDescriptionInit>
  getTransceivers?(): RTCRtpTransceiver[]
  setLocalDescription(desc: RTCSessionDescriptionInit): Promise<void>
  addIceCandidate(c: RTCIceCandidateInit): Promise<void>
  close(): void
}

export interface SessionDeps {
  bind: () => Promise<string>
  openSocket: () => SocketLike
  createPeer: () => PeerLike
  // The video codec to put first in the answer to each offer; undefined keeps the
  // station's order.
  preferCodec?: () => string | undefined | Promise<string | undefined>
  // sendAudio: the answer takes the audio both ways, so the player's microphone can go to the
  // station later without a new offer.
  sendAudio?: () => boolean
  refreshLogin: () => Promise<boolean>
  onTrack: (track: MediaStreamTrack) => void
  onInputChannel: (channel: RTCDataChannel | null) => void
  // The station's channel for the pad's state: unordered and never sent again.
  onPadChannel?: (channel: RTCDataChannel | null) => void
  onState: (state: SessionState) => void
  // Where the session id survives a page reload; null when nothing is stored.
  store: { load(): StoredSession | null; save(s: StoredSession): void; clear(): void }
  // Whether the player asked for the game now, by a button of the site; false for a reload or a
  // link, which then shows the session as ended rather than starting the game.
  mayBind?: boolean
  now?: () => number
  // trust checks each connection's station; onResult gets null when a new
  // connection starts and the outcome once it is known. Without it nothing is checked.
  trust?: {
    ownerKey: string
    onResult: (result: TrustResult | null) => void
    check?: (input: CheckInput) => Promise<TrustResult>
  }
  // keys gives the station the keys of the player's data when it asks for them: a
  // station that passed the check gets what prepare makes, any other a clean profile. onStart
  // hears where the station's start is: null when a new connection begins.
  keys?: {
    // prepare gives the message, what to do once the station runs the game with it, and what to do
    // with a Steam sign-in the station sends. station is what the check found of it
    // and whether the session runs the player's Steam.
    prepare: (station: StationFacts) => Promise<GivenKeys>
    onStart: (start: StartState | null) => void
    // keepSignIn keeps a Steam sign-in the station sends, from a connection whose station the
    // owner trusts with it, given keys or not.
    keepSignIn: (files: Record<string, string>) => Promise<void>
  }
}

// StationFacts: trusted — the owner trusts the station with the Steam sign-in; steam — the session
// runs the player's Steam (the station says so when it asks for the keys).
export interface StationFacts {
  trusted: boolean
  steam: boolean
}

export interface GivenKeys {
  message: object
  onRunning?: () => void
}

export interface StoredSession {
  sessionId: string
  gameId: string
  // When the client last had the session; the hub keeps it 5 minutes without a client.
  at: number
}

const RETRY_DELAYS_MS = [500, 1000, 2000, 4000, 8000]

// How long a connection waits for the station's identity channel; a station without one
// fails the check.
const IDENTITY_CHANNEL_WAIT_MS = 15_000

// StartError is a game that could not start, with its own heading for the player: a demo someone
// else plays is not "something went wrong".
export class StartError extends Error {
  readonly title: string
  constructor(title: string, message: string) {
    super(message)
    this.name = 'StartError'
    this.title = title
  }
}

// PlaySession drives one game session from the player's side: it binds the session with
// POST /play, connects the signaling WebSocket, answers the station's offer and reconnects
// with the same session when the connection breaks.
// startFailure is the station's reason a start failed, in a sentence for the player.
function startFailure(reason?: string): string {
  if (!reason) return 'The game could not start on the server.'
  return `${reason.charAt(0).toUpperCase()}${reason.slice(1)}.`
}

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

  constructor(gameId: string, deps: SessionDeps) {
    this.gameId = gameId
    this.deps = deps
    this.now = deps.now ?? Date.now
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
      const trust = this.checkStation(stationCert, sdp, answer.sdp ?? '', identity, current)
      this.startGame(keys, trust, current)
    } catch (err) {
      this.end('error', err instanceof Error ? err.message : String(err))
    }
  }

  // checkStation tells the page whether this connection's station is the one the owner
  // certified, and gives the outcome; that of a connection left behind does not reach the page.
  private checkStation(
    stationCert: string,
    offerSdp: string,
    answerSdp: string,
    identity: Promise<RTCDataChannel>,
    current: () => boolean,
  ): Promise<TrustResult> {
    const trust = this.deps.trust
    if (!trust) return Promise.resolve({ ok: false, reason: 'the server was not checked' })
    trust.onResult(null)
    const ask = (nonce: string) =>
      new Promise<string>((resolve, reject) => {
        const timer = setTimeout(
          () => reject(new Error('the server offers no handshake: it may need the new installer')),
          IDENTITY_CHANNEL_WAIT_MS,
        )
        void identity.then((ch) => {
          clearTimeout(timer)
          askStation(ch, nonce).then(resolve, reject)
        })
      })
    const result = (trust.check ?? checkStation)({
      ownerKey: trust.ownerKey,
      stationCert,
      offerSdp,
      answerSdp,
      ask,
    }).catch((err: unknown): TrustResult => ({ ok: false, reason: err instanceof Error ? err.message : String(err) }))
    void result.then((r) => {
      if (current()) trust.onResult(r)
    })
    return result
  }

  // startGame answers the station's keys channel: once it waits for the keys, a station that passed
  // the check gets those of the player's data, any other a clean profile. A start the
  // station could not make ends the session with its reason.
  private startGame(channel: Promise<RTCDataChannel>, trust: Promise<TrustResult>, current: () => boolean): void {
    const keys = this.deps.keys
    if (!keys) return
    void channel.then((ch) => {
      let answered = false
      let running: (() => void) | undefined
      ch.onmessage = (ev) => {
        if (!current()) return
        let msg: { state?: string; reason?: string; steam?: boolean; steam_sign_in?: Record<string, string> }
        try {
          msg = JSON.parse(String(ev.data)) as typeof msg
        } catch {
          return
        }
        if (msg.steam_sign_in) {
          // Kept for the next session; failing to keep it only costs a QR then.
          const files = msg.steam_sign_in
          void trust
            .then((checked) => (checked.ok && checked.trusted ? keys.keepSignIn(files) : undefined))
            .catch((err: unknown) => console.warn('the Steam sign-in was not kept', err))
        } else if (msg.state === 'failed') {
          this.deps.store.clear()
          this.end('error', startFailure(msg.reason))
        } else if (msg.state === 'waiting' && !answered) {
          answered = true
          void this.giveKeys(ch, trust, current, msg.steam === true).then((g) => (running = g?.onRunning))
        } else if (msg.state === 'starting' || msg.state === 'running') {
          if (msg.state === 'running') {
            running?.()
            running = undefined
          }
          keys.onStart(msg.state)
        }
      }
    })
  }

  // giveKeys sends the station its keys, or a clean profile, and gives what to do once it runs the
  // game with them.
  private async giveKeys(
    ch: RTCDataChannel,
    trust: Promise<TrustResult>,
    current: () => boolean,
    steam: boolean,
  ): Promise<GivenKeys | undefined> {
    const keys = this.deps.keys!
    keys.onStart('waiting')
    const checked = await trust
    if (!current()) return undefined
    let given: GivenKeys = { message: { clean: true } }
    if (checked.ok) {
      try {
        given = await keys.prepare({ trusted: checked.trusted, steam })
      } catch (err) {
        if (current()) this.end('error', err instanceof Error ? err.message : String(err))
        return undefined
      }
    }
    if (!current() || ch.readyState !== 'open') return undefined
    ch.send(JSON.stringify(given.message))
    return given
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

// sendAudioBack makes the answer's audio sendrecv: nothing goes until a track is put on its sender.
function sendAudioBack(peer: PeerLike): void {
  const audio = peer.getTransceivers?.().find((t) => t.receiver.track.kind === 'audio')
  if (audio) audio.direction = 'sendrecv'
}

// preferCodec puts the codec first in the answer to come: the station takes AV1 only from an
// answer that puts it first. A browser that cannot reorder answers in the offer's order.
function preferCodec(peer: PeerLike, mime: string): void {
  try {
    const video = peer.getTransceivers?.().find((t) => t.receiver.track.kind === 'video')
    const codecs = RTCRtpReceiver.getCapabilities?.('video')?.codecs
    if (!video || !codecs?.some((c) => c.mimeType.toLowerCase() === mime.toLowerCase())) return
    video.setCodecPreferences(preferFirst(codecs, mime))
  } catch {
    // The station's order stands.
  }
}
