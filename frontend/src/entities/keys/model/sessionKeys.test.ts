import { describe, expect, it, vi } from 'vitest'
import type { PlayerDevice, PlayerKeys, SteamSignIn } from '@/shared/api/keys'
import { fromBase64, newDataKey, newDeviceKey, rawPublicKey, toBase64, unwrapDataKey, wrapDataKey } from '../lib/crypto'
import type { KeyState, Unlocked } from './manager'
import {
  LAST_COPY_EVERY_MS,
  LAST_COPY_WAIT_MS,
  OlderCopyRefused,
  sessionKeys,
  type ArchiveMemory,
  type OlderCopy,
} from './sessionKeys'
import { keepSignIn, openSignIn, sealSignIn } from './steamSignIn'

async function device(id: string) {
  const pair = await newDeviceKey(false)
  const record: PlayerDevice = {
    id,
    name: id,
    kind: 'browser',
    createdAt: '0',
    publicKey: toBase64(await rawPublicKey(pair.publicKey)),
    endorsement: '',
    wrappedIdentity: '',
  }
  return { record, privateKey: pair.privateKey }
}

function memory(seen = 0): ArchiveMemory & { saw: number[] } {
  const saw: number[] = []
  return { saw, seen: () => seen, see: (_, v) => void saw.push(v) }
}

// world is user_1 with two devices; this browser is the first. archive is the hub's copy.
async function world(archive?: (devices: PlayerDevice[]) => Promise<PlayerKeys['archive']>) {
  const here = await device('dev-1')
  const phone = await device('dev-2')
  const devices = [here.record, phone.record]
  const keys: PlayerKeys = { player: 'user_1', devices, archive: archive ? await archive(devices) : undefined }
  const state: KeyState = { keys, account: 'a@b.c', player: 'user_1', identity: 'id', devices }
  const unlocked: Unlocked = {
    player: 'user_1',
    device: here.record,
    devicePrivate: here.privateKey,
    identityPrivate: here.privateKey,
  }
  const setNext = vi.fn(async (_v: string, _w: Record<string, string>) => ({}))
  return { state, unlocked, setNext, trusted: false, here, phone }
}

const sealedAs = (version: number, key: Uint8Array<ArrayBuffer>) => async (devices: PlayerDevice[]) => ({
  copyVersion: '9',
  sealed: true,
  archiveVersion: String(version),
  wraps: Object.fromEntries(
    await Promise.all(
      devices.map(async (d) => [d.id, toBase64(await wrapDataKey(fromBase64(d.publicKey), key, 'user_1'))]),
    ),
  ),
})

describe('sessionKeys', () => {
  it('opens the copy with this device and wraps the new key for every device', async () => {
    const old = newDataKey()
    const w = await world(sealedAs(3, old))
    const mem = memory(3)

    const { message: keys, onRunning } = await sessionKeys({ ...w, memory: mem, confirmOlder: async () => false })

    expect(keys.old_key).toBe(toBase64(old))
    expect(keys.old_version).toBe(3)
    expect(keys.new_version).toBe(4)
    expect(w.setNext).toHaveBeenCalledOnce()
    const [version, wraps] = w.setNext.mock.calls[0]!
    expect(version).toBe('4')
    expect(Object.keys(wraps).sort()).toEqual(['dev-1', 'dev-2'])
    const atPhone = await unwrapDataKey(
      w.phone.privateKey,
      fromBase64(w.phone.record.publicKey),
      fromBase64(wraps['dev-2']!),
      'user_1',
    )
    expect(toBase64(atPhone)).toBe(keys.new_key)
    // The version the game seals as is remembered once the station runs it, not before: a start
    // that fails leaves no copy of it.
    expect(mem.saw).toEqual([])
    onRunning()
    expect(mem.saw).toEqual([4])
  })

  it('takes a plain copy or none with no key to open it: the migration', async () => {
    const plain = await world(async () => ({ copyVersion: '9' }))
    const { message: keys } = await sessionKeys({ ...plain, memory: memory(), confirmOlder: async () => false })
    expect(keys).toMatchObject({ old_key: '', old_version: 0, new_version: 1 })

    const none = await world()
    expect((await sessionKeys({ ...none, memory: memory(), confirmOlder: async () => false })).message).toMatchObject({
      old_version: 0,
    })
  })

  it('asks the player before an older copy than this browser saw, and remembers the answer', async () => {
    const w = await world(sealedAs(3, newDataKey()))
    const asked: OlderCopy[] = []

    await expect(
      sessionKeys({ ...w, memory: memory(5), confirmOlder: async (c) => (asked.push(c), false) }),
    ).rejects.toBeInstanceOf(OlderCopyRefused)
    expect(asked).toEqual([{ seen: 5, offered: 3 }])
    expect(w.setNext).not.toHaveBeenCalled()

    const mem = memory(5)
    const { message: keys, onRunning } = await sessionKeys({ ...w, memory: mem, confirmOlder: async () => true })
    expect(keys.old_version).toBe(3)
    expect(keys.new_version).toBe(6)
    onRunning()
    expect(mem.saw).toEqual([6])
  })

  it("waits for the last game's copy before asking, and plays with it once it comes", async () => {
    const key = newDataKey()
    const w = await world(sealedAs(3, newDataKey()))
    // The copy of the game that just ended reaches the hub on the second read.
    const states = [
      w.state,
      { ...w.state, keys: { ...w.state.keys, archive: await sealedAs(5, key)(w.state.devices) } },
    ]
    const reload = vi.fn(async () => states.shift()!)
    const onWait = vi.fn()
    const confirm = vi.fn(async () => false)

    const { message: keys } = await sessionKeys({
      ...w,
      memory: memory(5),
      confirmOlder: confirm,
      reload,
      onWait,
      everyMs: 1,
    })

    expect(onWait).toHaveBeenCalledOnce()
    expect(confirm).not.toHaveBeenCalled()
    expect(keys.old_version).toBe(5)
  })

  it('asks about an older copy once the wait is over', async () => {
    const w = await world(sealedAs(3, newDataKey()))
    const confirm = vi.fn(async () => false)
    await expect(
      sessionKeys({
        ...w,
        memory: memory(5),
        confirmOlder: confirm,
        reload: async () => w.state,
        waitMs: 5,
        everyMs: 1,
      }),
    ).rejects.toBeInstanceOf(OlderCopyRefused)
    expect(confirm).toHaveBeenCalledWith({ seen: 5, offered: 3 })
  })

  // A copy the station lost never comes: the player is asked within 20 seconds, not kept a minute
  // over a spinner that says it takes a few seconds.
  it('asks about an older copy after 20 seconds by default', async () => {
    const w = await world(sealedAs(3, newDataKey()))
    const confirm = vi.fn(async () => false)
    const reload = vi.fn(async () => w.state)
    vi.useFakeTimers({ toFake: ['setTimeout', 'Date'] })
    try {
      const started = sessionKeys({ ...w, memory: memory(5), confirmOlder: confirm, reload })
      const refused = expect(started).rejects.toBeInstanceOf(OlderCopyRefused)
      await vi.advanceTimersByTimeAsync(20_000 + LAST_COPY_EVERY_MS)
      await refused
      expect(LAST_COPY_WAIT_MS).toBe(20_000)
      expect(confirm).toHaveBeenCalledWith({ seen: 5, offered: 3 })
      expect(reload).toHaveBeenCalledTimes(LAST_COPY_WAIT_MS / LAST_COPY_EVERY_MS)
    } finally {
      vi.useRealTimers()
    }
  })

  it('asks about a copy older by one version: the last game sealed newer', async () => {
    const w = await world(sealedAs(3, newDataKey()))
    const confirm = vi.fn(async () => false)
    await expect(sessionKeys({ ...w, memory: memory(4), confirmOlder: confirm })).rejects.toBeInstanceOf(
      OlderCopyRefused,
    )
    expect(confirm).toHaveBeenCalledWith({ seen: 4, offered: 3 })
  })

  it('takes a plain copy after a sealed one only if the player says so', async () => {
    const w = await world(async () => ({ copyVersion: '9' }))
    const confirm = vi.fn(async () => false)
    await expect(sessionKeys({ ...w, memory: memory(2), confirmOlder: confirm })).rejects.toBeInstanceOf(
      OlderCopyRefused,
    )
    expect(confirm).toHaveBeenCalledWith({ seen: 2, offered: 0 })
  })

  it('gives a trusted station the sign-in this device opens, and none to any other', async () => {
    const w = await world(sealedAs(3, newDataKey()))
    w.state.keys.steamSignIn = await sealSignIn({ 'local.vdf': btoa('token') }, w.state.devices, 'user_1', '7')

    const trusted = await sessionKeys({ ...w, trusted: true, memory: memory(3), confirmOlder: async () => false })
    expect(trusted.message.trusted).toBe(true)
    expect(trusted.message.steam_sign_in).toEqual({ 'local.vdf': btoa('token') })

    const other = await sessionKeys({ ...w, trusted: false, memory: memory(3), confirmOlder: async () => false })
    expect(other.message.trusted).toBe(false)
    expect(other.message.steam_sign_in).toBeUndefined()
  })

  it('keeps a sign-in the trusted station sends, newer than the hub’s, for every device', async () => {
    const w = await world(sealedAs(3, newDataKey()))
    w.state.keys.steamSignIn = { version: '9000000000000', sealed: '', wraps: {} }
    const setSignIn = vi.fn(async (_s: SteamSignIn) => ({}))

    await keepSignIn({ 'local.vdf': btoa('renewed') }, w.state, setSignIn, 5)

    const [kept] = setSignIn.mock.calls[0]!
    expect(kept.version).toBe('9000000000001')
    expect(Object.keys(kept.wraps ?? {}).sort()).toEqual(['dev-1', 'dev-2'])
    expect(
      await openSignIn(kept, { ...w.unlocked, device: w.phone.record, devicePrivate: w.phone.privateKey }, 'user_1'),
    ).toEqual({
      'local.vdf': btoa('renewed'),
    })
  })

  it('refuses a copy this device has no wrap of', async () => {
    const w = await world(async () => ({ copyVersion: '9', sealed: true, archiveVersion: '3', wraps: {} }))
    await expect(sessionKeys({ ...w, memory: memory(), confirmOlder: async () => true })).rejects.toThrow('cannot open')
  })
})
