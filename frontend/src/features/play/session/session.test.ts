import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CheckInput, TrustResult } from './stationTrust'
import {
  PlaySession,
  StartError,
  type GivenKeys,
  type PeerLike,
  type SessionDeps,
  type SessionState,
  type SocketLike,
  type StationFacts,
  type StoredSession,
} from './session'

class FakeSocket implements SocketLike {
  onopen: (() => void) | null = null
  onmessage: ((ev: { data: unknown }) => void) | null = null
  onclose: ((ev: { code: number; reason: string }) => void) | null = null
  sent: Record<string, unknown>[] = []
  closed = false
  send(data: string) {
    this.sent.push(JSON.parse(data))
  }
  close() {
    this.closed = true
  }
  serverSends(msg: object) {
    this.onmessage?.({ data: JSON.stringify(msg) })
  }
  serverCloses(code: number, reason = '') {
    this.onclose?.({ code, reason })
  }
}

class FakePeer implements PeerLike {
  onicecandidate: PeerLike['onicecandidate'] = null
  ontrack: PeerLike['ontrack'] = null
  ondatachannel: PeerLike['ondatachannel'] = null
  onconnectionstatechange: (() => void) | null = null
  connectionState: RTCPeerConnectionState = 'new'
  remote: RTCSessionDescriptionInit | null = null
  added: RTCIceCandidateInit[] = []
  closed = false
  async setRemoteDescription(d: RTCSessionDescriptionInit) {
    this.remote = d
  }
  async createAnswer() {
    return { type: 'answer' as const, sdp: 'answer-sdp' }
  }
  async setLocalDescription() {}
  async addIceCandidate(c: RTCIceCandidateInit) {
    if (!this.remote) throw new Error('no remote description')
    this.added.push(c)
  }
  close() {
    this.closed = true
  }
  becomes(state: RTCPeerConnectionState) {
    this.connectionState = state
    this.onconnectionstatechange?.()
  }
}

const offer = { message_type: 'MESSAGE_TYPE_OFFER', session_description: { sdp: 'offer-sdp', type: 'offer' } }
const candidate = (c: string) => ({
  message_type: 'MESSAGE_TYPE_CANDIDATE',
  ice_candidate: { candidate: c, sdp_mid: '0', sdp_mline_index: 0 },
})

function setup(overrides: Partial<SessionDeps> = {}) {
  const sockets: FakeSocket[] = []
  const peers: FakePeer[] = []
  const states: SessionState[] = []
  let stored: StoredSession | null = null
  const deps: SessionDeps = {
    bind: vi.fn(async () => 'session-1'),
    openSocket: () => {
      const s = new FakeSocket()
      sockets.push(s)
      return s
    },
    createPeer: () => {
      const p = new FakePeer()
      peers.push(p)
      return p
    },
    refreshLogin: vi.fn(async () => false),
    onTrack: () => {},
    onInputChannel: () => {},
    onState: (s) => states.push(s),
    store: {
      load: () => stored,
      save: (s) => {
        stored = s
      },
      clear: () => {
        stored = null
      },
    },
    ...overrides,
  }
  return {
    deps,
    sockets,
    peers,
    socket: (i = 0) => sockets[i]!,
    peer: (i = 0) => peers[i]!,
    states,
    stored: () => stored,
    setStored: (s: StoredSession) => (stored = s),
  }
}

describe('PlaySession', () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] }))
  afterEach(() => vi.useRealTimers())

  it('binds, sends the handshake and answers the offer', async () => {
    const t = setup()
    await new PlaySession('game-1', t.deps).start()
    const ws = t.socket(0)
    ws.onopen?.()
    expect(ws.sent[0]).toEqual({ session_id: 'session-1', message_type: 'answer' })

    ws.serverSends(offer)
    await vi.waitFor(() => expect(ws.sent).toHaveLength(2))
    expect(t.peer(0).remote).toEqual({ type: 'offer', sdp: 'offer-sdp' })
    expect(ws.sent[1]).toEqual({ message_type: 'answer', session_description: { sdp: 'answer-sdp', type: 'answer' } })
  })

  it('takes the audio both ways in the answer only when the microphone is asked for', async () => {
    for (const asked of [false, true]) {
      const audio = { receiver: { track: { kind: 'audio' } }, direction: 'recvonly' as RTCRtpTransceiverDirection }
      const t = setup({
        sendAudio: () => asked,
        createPeer: () => {
          const p = new FakePeer()
          ;(p as PeerLike).getTransceivers = () => [audio as unknown as RTCRtpTransceiver]
          t.peers.push(p)
          return p
        },
      })
      await new PlaySession('game-1', t.deps).start()
      const ws = t.socket(0)
      ws.onopen?.()
      ws.serverSends(offer)
      await vi.waitFor(() => expect(ws.sent).toHaveLength(2))
      expect(audio.direction).toBe(asked ? 'sendrecv' : 'recvonly')
    }
  })

  it('checks the station of each connection with its offer, answer and identity channel', async () => {
    const results: unknown[] = []
    const inputs: CheckInput[] = []
    const t = setup({
      trust: {
        ownerKey: 'owner-key',
        onResult: (r) => results.push(r),
        check: async (input) => {
          inputs.push(input)
          return { ok: true, station: 'alice-pc', trusted: false }
        },
      },
    })
    await new PlaySession('game-1', t.deps).start()
    const ws = t.socket(0)
    ws.onopen?.()
    ws.serverSends({ ...offer, station_cert: '{"body":"b","signature":"s"}' })

    await vi.waitFor(() => expect(results).toEqual([null, { ok: true, station: 'alice-pc', trusted: false }]))
    expect(inputs[0]).toMatchObject({
      ownerKey: 'owner-key',
      stationCert: '{"body":"b","signature":"s"}',
      offerSdp: 'offer-sdp',
      answerSdp: 'answer-sdp',
    })
  })

  it('fails the check when the station offers no identity channel', async () => {
    const results: (TrustResult | null)[] = []
    const t = setup({
      trust: {
        ownerKey: 'k',
        onResult: (r) => results.push(r),
        check: (input) => input.ask('nonce').then(() => ({ ok: true, station: '', trusted: false })),
      },
    })
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).onopen?.()
    t.socket(0).serverSends(offer)
    await vi.waitFor(() => expect(results).toEqual([null]))

    await vi.advanceTimersByTimeAsync(15_000)
    await vi.waitFor(() => expect(results).toHaveLength(2))
    expect(results[1]).toMatchObject({ ok: false })
  })

  // The station's keys channel: it asks for the keys of the player's data once.
  class FakeChannel {
    onmessage: ((ev: { data: unknown }) => void) | null = null
    readyState = 'open'
    sent: unknown[] = []
    readonly label: string
    constructor(label: string) {
      this.label = label
    }
    send(data: string) {
      this.sent.push(JSON.parse(data))
    }
    says(msg: object) {
      this.onmessage?.({ data: JSON.stringify(msg) })
    }
  }

  async function withKeys(
    trusted: boolean,
    prepare: (station: StationFacts) => Promise<GivenKeys>,
    signInTrusted = false,
    keepSignIn: (files: Record<string, string>) => Promise<void> = async () => {},
  ) {
    const starts: unknown[] = []
    const t = setup({
      trust: {
        ownerKey: 'k',
        onResult: () => {},
        check: async () =>
          trusted ? { ok: true, station: 'pc', trusted: signInTrusted } : { ok: false, reason: 'no' },
      },
      keys: { prepare, onStart: (s) => starts.push(s), keepSignIn },
    })
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).onopen?.()
    t.socket(0).serverSends(offer)
    await vi.waitFor(() => expect(t.peers).toHaveLength(1))
    await vi.waitFor(() => expect(t.peer(0).ondatachannel).not.toBeNull())
    // The station's channel comes once the answer is out.
    await vi.waitFor(() => expect(t.socket(0).sent).toHaveLength(2))
    const ch = new FakeChannel('keys')
    t.peer(0).ondatachannel?.({ channel: ch as unknown as RTCDataChannel })
    await vi.waitFor(() => expect(ch.onmessage).not.toBeNull())
    return { t, ch, starts }
  }

  it("hands the station's pad channel over, and takes it back when the connection goes", async () => {
    const pads: (RTCDataChannel | null)[] = []
    const t = setup({ onPadChannel: (ch) => pads.push(ch) })
    const session = new PlaySession('game-1', t.deps)
    await session.start()
    t.socket(0).onopen?.()
    t.socket(0).serverSends(offer)
    await vi.waitFor(() => expect(t.peer(0)?.ondatachannel).toBeTruthy())
    const pad = new FakeChannel('pad') as unknown as RTCDataChannel
    t.peer(0).ondatachannel?.({ channel: pad })
    expect(pads.at(-1)).toBe(pad)
    session.leave()
    expect(pads.at(-1)).toBeNull()
  })

  it('gives a checked station the keys of the player data when it waits for them', async () => {
    const onRunning = vi.fn()
    const prepare = vi.fn(async () => ({ message: { new_key: 'k', new_version: 1 }, onRunning }))
    const { ch, starts } = await withKeys(true, prepare)

    ch.says({ state: 'waiting' })
    await vi.waitFor(() => expect(ch.sent).toEqual([{ new_key: 'k', new_version: 1 }]))
    ch.says({ state: 'waiting' })
    ch.says({ state: 'starting' })
    expect(onRunning).not.toHaveBeenCalled()
    ch.says({ state: 'running' })
    ch.says({ state: 'running' })

    expect(onRunning).toHaveBeenCalledOnce()
    expect(prepare).toHaveBeenCalledOnce()
    expect(starts).toEqual([null, 'waiting', 'starting', 'running', 'running'])
  })

  // prepare hears whether the owner trusts the station and whether the session runs
  // Steam.
  it('tells prepare what the check and the station say', async () => {
    const prepare = vi.fn(async (_s: StationFacts) => ({ message: { trusted: true } }))
    const { ch } = await withKeys(true, prepare, true)

    ch.says({ state: 'waiting', steam: true })
    await vi.waitFor(() => expect(ch.sent).toEqual([{ trusted: true }]))
    expect(prepare).toHaveBeenCalledWith({ trusted: true, steam: true })
  })

  // A connection after a reconnect or a reload gives the station no keys: the game runs already.
  // A sign-in its Steam renews then is kept all the same, from a trusted station only.
  it('keeps a trusted station’s sign-in on any connection, and no other station’s', async () => {
    const kept = vi.fn(async (_f: Record<string, string>) => {})
    const prepare = vi.fn(async () => ({ message: {} }))
    const { ch } = await withKeys(true, prepare, true, kept)

    ch.says({ state: 'running' })
    ch.says({ steam_sign_in: { 'local.vdf': 'dG9rZW4=' } })
    await vi.waitFor(() => expect(kept).toHaveBeenCalledWith({ 'local.vdf': 'dG9rZW4=' }))
    expect(prepare).not.toHaveBeenCalled()
  })

  it.each([
    ['a station the owner does not trust', true],
    ['a station that failed the check', false],
  ])('keeps no sign-in from %s', async (_name, checked) => {
    const kept = vi.fn(async (_f: Record<string, string>) => {})
    const { ch } = await withKeys(checked, async () => ({ message: {} }), false, kept)

    ch.says({ steam_sign_in: { 'local.vdf': 'dG9rZW4=' } })
    await Promise.resolve()
    await Promise.resolve()
    expect(kept).not.toHaveBeenCalled()
  })

  it('gives a station that failed the check a clean profile, never the keys', async () => {
    const prepare = vi.fn(async () => ({ message: {} }))
    const { ch } = await withKeys(false, prepare)

    ch.says({ state: 'waiting' })
    await vi.waitFor(() => expect(ch.sent).toEqual([{ clean: true }]))
    expect(prepare).not.toHaveBeenCalled()
  })

  it('ends a session that could not bind with the heading of its failure', async () => {
    const t = setup({
      bind: vi.fn(async () => {
        throw new StartError('The demo is busy', 'Someone is playing the demo right now.')
      }),
    })
    await new PlaySession('game-1', t.deps).start()
    expect(t.states.at(-1)).toEqual({
      phase: 'ended',
      reason: 'error',
      message: 'Someone is playing the demo right now.',
      title: 'The demo is busy',
    })
  })

  it('ends the session with the reason of a start the station could not make', async () => {
    const { t, ch } = await withKeys(true, async () => ({ message: {} }))
    t.setStored({ sessionId: 'session-1', gameId: 'game-1', at: 0 })

    ch.says({ state: 'failed', reason: 'your saved games did not open on the server' })

    expect(t.states.at(-1)).toEqual({
      phase: 'ended',
      reason: 'error',
      message: 'Your saved games did not open on the server.',
    })
    expect(t.stored()).toBeNull()
  })

  it('ends the session when the keys cannot be made', async () => {
    const { t, ch } = await withKeys(true, async () => {
      throw new Error('You chose not to play with the older copy of your saved games.')
    })

    ch.says({ state: 'waiting' })
    await vi.waitFor(() =>
      expect(t.states.at(-1)).toEqual({
        phase: 'ended',
        reason: 'error',
        message: 'You chose not to play with the older copy of your saved games.',
      }),
    )
    expect(ch.sent).toEqual([])
  })

  it('takes tracks only from the current connection of a live session', async () => {
    const tracks: string[] = []
    const t = setup({ onTrack: (track) => tracks.push(track.id) })
    const session = new PlaySession('game-1', t.deps)
    await session.start()
    t.socket(0).serverSends(offer)
    await vi.waitFor(() => expect(t.peers).toHaveLength(1))
    t.socket(0).serverSends(offer) // a new offer: a new connection
    await vi.waitFor(() => expect(t.peers).toHaveLength(2))

    const track = (id: string) => ({ track: { id } as MediaStreamTrack })
    t.peer(0).ontrack?.(track('stale') as RTCTrackEvent)
    t.peer(1).ontrack?.(track('live') as RTCTrackEvent)
    session.leave()
    t.peer(1).ontrack?.(track('after-leave') as RTCTrackEvent)

    expect(tracks).toEqual(['live'])
  })

  it('applies candidates that arrive before the offer after it', async () => {
    const t = setup()
    await new PlaySession('game-1', t.deps).start()
    const ws = t.socket(0)
    ws.serverSends(candidate('early'))
    ws.serverSends(offer)
    ws.serverSends(candidate('late'))
    await vi.waitFor(() => expect(t.peer(0).added.map((c) => c.candidate)).toEqual(['early', 'late']))
  })

  it('becomes streaming when the peer connects', async () => {
    const t = setup()
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).serverSends(offer)
    await vi.waitFor(() => expect(t.peers).toHaveLength(1))
    t.peer(0).becomes('connected')
    expect(t.states.at(-1)).toEqual({ phase: 'streaming' })
  })

  it('connects again on restartStream while streaming, keeping the session', async () => {
    const t = setup()
    const session = new PlaySession('game-1', t.deps)
    await session.start()
    t.socket(0).serverSends(offer)
    await vi.waitFor(() => expect(t.peers).toHaveLength(1))
    t.peer(0).becomes('connected')
    session.restartStream()
    expect(t.states.at(-1)).toEqual({ phase: 'reconnecting', attempt: 1 })
    vi.advanceTimersByTime(500)
    expect(t.sockets).toHaveLength(2)
  })

  it('reconnects with the same session when the socket breaks', async () => {
    const t = setup()
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).serverCloses(1006)
    expect(t.states.at(-1)).toEqual({ phase: 'reconnecting', attempt: 1 })

    vi.advanceTimersByTime(500)
    expect(t.sockets).toHaveLength(2)
    t.socket(1).onopen?.()
    expect(t.socket(1).sent[0]).toEqual({ session_id: 'session-1', message_type: 'answer' })
    expect(t.deps.bind).toHaveBeenCalledTimes(1)
  })

  it('starts over when the session is gone', async () => {
    const t = setup()
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).serverCloses(4404, 'session_not_found')
    expect(t.states.at(-1)).toEqual({ phase: 'ended', reason: 'restart', message: undefined })
    expect(t.stored()).toBeNull()
  })

  it('starts a new session on "Start again" after the old one is gone', async () => {
    const t = setup({ bind: vi.fn().mockResolvedValueOnce('session-1').mockResolvedValueOnce('session-2') })
    const first = new PlaySession('game-1', t.deps)
    await first.start()
    t.socket(0).serverCloses(4404, 'session_not_found')
    // "Start again": the page leaves the ended session and starts another.
    first.leave()
    expect(t.stored()).toBeNull()

    await new PlaySession('game-1', t.deps).start()
    t.socket(1).onopen?.()
    expect(t.deps.bind).toHaveBeenCalledTimes(2)
    expect(t.socket(1).sent[0]).toMatchObject({ session_id: 'session-2' })
  })

  it('refreshes the login once on 4401', async () => {
    const t = setup({ refreshLogin: vi.fn(async () => true) })
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).serverCloses(4401)
    await vi.waitFor(() => expect(t.sockets).toHaveLength(2))
    t.socket(1).serverCloses(4401)
    expect(t.states.at(-1)).toMatchObject({ phase: 'ended', reason: 'login' })
  })

  it('resumes a stored session of the same game without binding', async () => {
    const t = setup()
    t.setStored({ sessionId: 'kept', gameId: 'game-1', at: Date.now() })
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).onopen?.()
    expect(t.deps.bind).not.toHaveBeenCalled()
    expect(t.socket(0).sent[0]).toMatchObject({ session_id: 'kept' })
  })

  it('shows an expired session as ended on a reload instead of binding a new one', async () => {
    const t = setup({ mayBind: false })
    t.setStored({ sessionId: 'old', gameId: 'game-1', at: Date.now() - 6 * 60 * 1000 })
    await new PlaySession('game-1', t.deps).start()
    expect(t.deps.bind).not.toHaveBeenCalled()
    expect(t.sockets).toHaveLength(0)
    expect(t.states.at(-1)).toEqual({ phase: 'ended', reason: 'restart', message: undefined })
  })

  it('still resumes a live session on a reload', async () => {
    const t = setup({ mayBind: false })
    t.setStored({ sessionId: 'kept', gameId: 'game-1', at: Date.now() })
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).onopen?.()
    expect(t.socket(0).sent[0]).toMatchObject({ session_id: 'kept' })
  })

  it('gives up after the hub has dropped the session', async () => {
    const t = setup()
    await new PlaySession('game-1', t.deps).start()
    t.socket(0).serverCloses(1006)
    vi.advanceTimersByTime(5 * 60 * 1000)
    // The last attempt fails too.
    t.sockets.at(-1)!.serverCloses(1006)
    expect(t.states.at(-1)).toMatchObject({ phase: 'ended', reason: 'restart' })
  })

  it('forgets the session of a game the player ended, once', async () => {
    const t = setup()
    const session = new PlaySession('game-1', t.deps)
    await session.start()
    expect(t.stored()).not.toBeNull()
    session.finish()
    session.finish()
    expect(t.stored()).toBeNull()
    expect(t.states.filter((s) => s.phase === 'ended')).toEqual([{ phase: 'ended', reason: 'restart' }])
  })

  it('keeps the session when the player leaves', async () => {
    const t = setup()
    const session = new PlaySession('game-1', t.deps)
    await session.start()
    session.leave()
    expect(t.socket(0).closed).toBe(true)
    expect(t.stored()).toMatchObject({ sessionId: 'session-1', gameId: 'game-1' })
  })

  it('keeps a session bound after the page left, and the next page resumes it', async () => {
    let resolveBind: (id: string) => void = () => {}
    const t = setup({ bind: vi.fn(() => new Promise<string>((r) => (resolveBind = r))) })
    const first = new PlaySession('game-1', t.deps)
    const started = first.start()
    first.leave()
    resolveBind('bound-late')
    await started
    expect(t.stored()).toMatchObject({ sessionId: 'bound-late' })
    expect(t.sockets).toHaveLength(0)

    await new PlaySession('game-1', t.deps).start()
    t.socket(0).onopen?.()
    expect(t.deps.bind).toHaveBeenCalledTimes(1)
    expect(t.socket(0).sent[0]).toMatchObject({ session_id: 'bound-late' })
  })
})
