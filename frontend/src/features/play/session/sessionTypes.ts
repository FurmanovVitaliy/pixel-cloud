import type { CheckInput, TrustResult } from './stationTrust'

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
