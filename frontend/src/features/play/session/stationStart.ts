import { askStation, checkStation, type TrustResult } from './stationTrust'
import type { EndReason, GivenKeys, SessionDeps } from './sessionTypes'

// The steps after a connection is answered: the check of its station, and the start of the game on
// the station's keys channel. current tells whether the connection is still the session's live one;
// a connection left behind reaches nothing.

// How long a connection waits for the station's identity channel; a station without one
// fails the check.
const IDENTITY_CHANNEL_WAIT_MS = 15_000

// startFailure is the station's reason a start failed, in a sentence for the player.
function startFailure(reason?: string): string {
  if (!reason) return 'The game could not start on the server.'
  return `${reason.charAt(0).toUpperCase()}${reason.slice(1)}.`
}

// checkStation tells the page whether this connection's station is the one the owner
// certified, and gives the outcome; that of a connection left behind does not reach the page.
export function checkConnection(
  trust: SessionDeps['trust'],
  stationCert: string,
  offerSdp: string,
  answerSdp: string,
  identity: Promise<RTCDataChannel>,
  current: () => boolean,
): Promise<TrustResult> {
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
// session is what of the session the start reaches: its keys, the store of its id and its end.
export interface StartSession {
  keys: SessionDeps['keys']
  clearStore: () => void
  end: (reason: EndReason, message?: string) => void
}

export function startGame(
  session: StartSession,
  channel: Promise<RTCDataChannel>,
  trust: Promise<TrustResult>,
  current: () => boolean,
): void {
  const keys = session.keys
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
        session.clearStore()
        session.end('error', startFailure(msg.reason))
      } else if (msg.state === 'waiting' && !answered) {
        answered = true
        void giveKeys(session, ch, trust, current, msg.steam === true).then((g) => (running = g?.onRunning))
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
async function giveKeys(
  session: StartSession,
  ch: RTCDataChannel,
  trust: Promise<TrustResult>,
  current: () => boolean,
  steam: boolean,
): Promise<GivenKeys | undefined> {
  const keys = session.keys!
  keys.onStart('waiting')
  const checked = await trust
  if (!current()) return undefined
  let given: GivenKeys = { message: { clean: true } }
  if (checked.ok) {
    try {
      given = await keys.prepare({ trusted: checked.trusted, steam })
    } catch (err) {
      if (current()) session.end('error', err instanceof Error ? err.message : String(err))
      return undefined
    }
  }
  if (!current() || ch.readyState !== 'open') return undefined
  ch.send(JSON.stringify(given.message))
  return given
}
