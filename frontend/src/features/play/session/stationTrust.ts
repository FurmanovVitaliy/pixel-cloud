// The browser's check that the stream comes from a station the owner accepted:
// the owner's StationCert of it, the DTLS fingerprint of the offer against the one the owner
// signed, and the station's signature of a nonce over both ends of this connection. A failed
// check only warns the player for now; nothing secret goes to the station yet.

interface StationCert {
  name: string
  identity: string
  fingerprint: string
  // trusted is the owner's word that the station may keep the player's Steam sign-in;
  // a certificate from before has none and is not trusted.
  trusted?: boolean
}

// trusted: the owner trusts the station with the player's Steam sign-in.
export type TrustResult = { ok: true; station: string; trusted: boolean } | { ok: false; reason: string }

const HANDSHAKE_TIMEOUT_MS = 15_000

const fromBase64 = (text: string): Uint8Array<ArrayBuffer> => Uint8Array.from(atob(text), (c) => c.charCodeAt(0))

async function verifyEd25519(publicKey: string, message: Uint8Array<ArrayBuffer>, signature: string): Promise<boolean> {
  const key = await crypto.subtle.importKey('raw', fromBase64(publicKey), { name: 'Ed25519' }, false, ['verify'])
  return crypto.subtle.verify({ name: 'Ed25519' }, key, fromBase64(signature), message)
}

// openStationCert checks the owner's signature of a StationCert, the {body, signature} JSON
// the hub puts on the offer, and returns what it certifies.
async function openStationCert(text: string, ownerKey: string): Promise<StationCert> {
  const doc = JSON.parse(text) as { body?: string; signature?: string }
  if (!doc.body || !doc.signature) throw new Error('the station certificate is not a signed document')
  const body = fromBase64(doc.body)
  if (!(await verifyEd25519(ownerKey, body, doc.signature))) {
    throw new Error('the station certificate is not signed by the owner')
  }
  return JSON.parse(new TextDecoder().decode(body)) as StationCert
}

// sdpFingerprint is the first a=fingerprint of an SDP in the station's form, "sha-256 AB:CD:...".
export function sdpFingerprint(sdp: string): string {
  for (const line of sdp.split(/\r?\n/)) {
    const value = line.trim().match(/^a=fingerprint:(\S+) (\S+)$/)
    if (value && value[1] && value[2]) return `${value[1].toLowerCase()} ${value[2].toUpperCase()}`
  }
  return ''
}

// handshakeMessage is what the station signs; station-node/pkg/wrtc — HandshakeMessage builds
// the same text.
export const handshakeMessage = (nonce: string, stationFingerprint: string, playerFingerprint: string) =>
  new TextEncoder().encode(`pixel-cloud station handshake v1\n${nonce}\n${stationFingerprint}\n${playerFingerprint}`)

// askStation sends a nonce on the station's identity channel and resolves with its signature.
export function askStation(channel: RTCDataChannel, nonce: string, timeoutMs = HANDSHAKE_TIMEOUT_MS): Promise<string> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('the station did not answer the handshake')), timeoutMs)
    channel.onmessage = (ev) => {
      clearTimeout(timer)
      try {
        resolve((JSON.parse(String(ev.data)) as { signature: string }).signature)
      } catch {
        reject(new Error('the station answered the handshake with nonsense'))
      }
    }
    const send = () => channel.send(JSON.stringify({ nonce }))
    if (channel.readyState === 'open') send()
    else channel.onopen = send
  })
}

export interface CheckInput {
  ownerKey: string
  stationCert: string
  offerSdp: string
  answerSdp: string
  // ask sends the nonce to the station and resolves with its signature, base64.
  ask: (nonce: string) => Promise<string>
}

// checkStation runs the whole check; it never throws, a failure is a reason for the warning.
export async function checkStation(input: CheckInput): Promise<TrustResult> {
  try {
    if (!input.ownerKey) return { ok: false, reason: 'this site was built without the owner’s key' }
    if (!input.stationCert) return { ok: false, reason: 'the server has no certificate from the owner' }
    const cert = await openStationCert(input.stationCert, input.ownerKey)
    const stationFingerprint = sdpFingerprint(input.offerSdp)
    if (cert.fingerprint !== stationFingerprint) {
      return { ok: false, reason: 'the connection does not come from the server the owner certified' }
    }
    const nonce = btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))))
    const signature = await input.ask(nonce)
    const message = handshakeMessage(nonce, stationFingerprint, sdpFingerprint(input.answerSdp))
    if (!(await verifyEd25519(cert.identity, message, signature))) {
      return { ok: false, reason: 'the server could not prove who it is' }
    }
    return { ok: true, station: cert.name, trusted: cert.trusted === true }
  } catch (err) {
    return { ok: false, reason: err instanceof Error ? err.message : String(err) }
  }
}
