import { describe, expect, it } from 'vitest'
import { ICE_SERVERS } from '@/shared/config'
import { connectionPath, iceSource, toIceServers } from './ice'

describe('toIceServers', () => {
  it('keeps the password only for a server that has one', () => {
    expect(
      toIceServers([
        { urls: ['stun:stun.example:3478'], username: '', credential: '' },
        { urls: ['turn:vps.example:3478'], username: '1700000000:user_2', credential: 'secret' },
        { urls: [] },
      ]),
    ).toEqual([
      { urls: ['stun:stun.example:3478'] },
      { urls: ['turn:vps.example:3478'], username: '1700000000:user_2', credential: 'secret' },
    ])
  })
})

describe('iceSource', () => {
  it('starts with the built-in servers and takes the loaded ones', async () => {
    const loaded = [{ urls: ['turn:vps.example:3478'], username: 'u', credential: 'c' }]
    const source = iceSource(async () => loaded)
    expect(source.current()).toBe(ICE_SERVERS)
    await source.refresh()
    expect(source.current()).toBe(loaded)
  })

  it('keeps the last servers when loading fails, gives nothing or is late', async () => {
    const failing = iceSource(async () => {
      throw new Error('offline')
    })
    await failing.refresh()
    expect(failing.current()).toBe(ICE_SERVERS)

    const empty = iceSource(async () => [])
    await empty.refresh()
    expect(empty.current()).toBe(ICE_SERVERS)

    const late = iceSource(() => new Promise<RTCIceServer[]>(() => {}), 10)
    await late.refresh()
    expect(late.current()).toBe(ICE_SERVERS)
  })
})

describe('connectionPath', () => {
  const stats = (candidateType: string, state = 'succeeded', remoteType = 'srflx') =>
    [
      { id: 'L', type: 'local-candidate', timestamp: 0, candidateType },
      { id: 'R', type: 'remote-candidate', timestamp: 0, candidateType: remoteType },
      {
        id: 'P',
        type: 'candidate-pair',
        timestamp: 0,
        nominated: true,
        state,
        localCandidateId: 'L',
        remoteCandidateId: 'R',
      },
    ] as unknown as RTCStats[]

  it('names the relay and the direct path', () => {
    expect(connectionPath(stats('relay'))).toBe('relay')
    expect(connectionPath(stats('host'))).toBe('direct')
    expect(connectionPath(stats('srflx'))).toBe('direct')
  })

  it("tells the station in the same network: its own address answers, not the router's", () => {
    expect(connectionPath(stats('host', 'succeeded', 'host'))).toBe('lan')
    expect(connectionPath(stats('host', 'succeeded', 'prflx'))).toBe('direct')
    expect(connectionPath(stats('relay', 'succeeded', 'host'))).toBe('relay')
  })

  it('is unknown until a pair is in use', () => {
    expect(connectionPath(stats('relay', 'in-progress'))).toBeUndefined()
    expect(connectionPath([])).toBeUndefined()
  })
})
