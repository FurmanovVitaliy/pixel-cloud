import { ICE_SERVERS } from '../config'

const LOAD_TIMEOUT_MS = 3000

// What GET /play/ice-servers gives: STUN servers and, when the hub has one, the VPS's relay
// with a password of the player's own that lasts a day.
export interface IceServerReply {
  urls?: string[]
  username?: string
  credential?: string
}

// toIceServers keeps what a browser accepts: a server without a password carries none.
export function toIceServers(reply: IceServerReply[]): RTCIceServer[] {
  return reply
    .filter((s) => (s.urls?.length ?? 0) > 0)
    .map((s) =>
      s.username ? { urls: s.urls!, username: s.username, credential: s.credential ?? '' } : { urls: s.urls! },
    )
}

// iceSource holds the servers the page's connections are made through. A refresh that fails
// or takes too long leaves the last list: the connection is then tried without the relay.
export function iceSource(load: () => Promise<RTCIceServer[]>, timeoutMs = LOAD_TIMEOUT_MS) {
  let servers = ICE_SERVERS
  const refresh = async (): Promise<void> => {
    let timer: ReturnType<typeof setTimeout> | undefined
    try {
      const late = new Promise<never>((_, reject) => {
        timer = setTimeout(() => reject(new Error('timeout')), timeoutMs)
      })
      const next = await Promise.race([load(), late])
      if (next.length > 0) servers = next
    } catch {
      // The last list stays.
    } finally {
      clearTimeout(timer)
    }
  }
  return { current: () => servers, refresh }
}

// lan: the station answers at its own address in the player's network.
export type ConnectionPath = 'lan' | 'direct' | 'relay'

// connectionPath tells whether the stream comes straight from the station or through the
// VPS's relay; undefined until a pair of addresses is in use.
export function connectionPath(reports: Iterable<RTCStats>): ConnectionPath | undefined {
  const all = [...reports]
  const pair = all.find(
    (r) =>
      r.type === 'candidate-pair' &&
      (r as RTCIceCandidatePairStats).nominated &&
      (r as RTCIceCandidatePairStats).state === 'succeeded',
  ) as RTCIceCandidatePairStats | undefined
  if (!pair) return undefined
  const local = all.find((r) => r.id === pair.localCandidateId) as { candidateType?: string } | undefined
  if (!local?.candidateType) return undefined
  if (local.candidateType === 'relay') return 'relay'
  const remote = all.find((r) => r.id === pair.remoteCandidateId) as { candidateType?: string } | undefined
  return remote?.candidateType === 'host' ? 'lan' : 'direct'
}
