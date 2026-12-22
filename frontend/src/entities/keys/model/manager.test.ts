import { describe, expect, it } from 'vitest'
import type { NewDevice, PlayerDevice, PlayerKeys, Revocation } from '@/shared/api/keys'
import {
  deviceMessage,
  fromBase64,
  newDataKey,
  newDeviceKey,
  newIdentityKey,
  rawPublicKey,
  recoveryMessage,
  sealPrivateKey,
  sign,
  toBase64,
  unwrapDataKey,
  verify,
  wrapDataKey,
  wrapIdentity,
  wrapRecoveryChallenge,
} from '../lib/crypto'
import {
  addPasskey,
  addPassword,
  addRecovery,
  addRemoteBrowser,
  addThisBrowser,
  dropDeadBrowsers,
  rebindBrowser,
  KeysChangedError,
  loadKeys,
  replacePassword,
  resealAfterReset,
  revoke,
  setUp,
  setUpWithPassword,
  signRecovery,
  unlockHere,
  unlockWithPasskey,
  unlockWithPassword,
  unlockWithRecoveryCode,
  type KeyDeps,
  type LocalKeys,
  type Pin,
} from './manager'
import { newRecoveryCode, recoverySecret } from '../lib/recovery'

// fakeHub keeps the player's keys as the hub does, without checking them: the browser must.
// PASSWORD_VALUE is the login value of the player's password the fake hub takes.
const PASSWORD_VALUE = 'pw-value'

class FakeHub {
  player = 'user_1'
  identityKey?: string
  chain: PlayerKeys['identityChain'] = []
  devices: PlayerDevice[] = []
  archive?: PlayerKeys['archive']
  pending?: PlayerKeys['pending']
  private next = 0

  get = async (): Promise<PlayerKeys> =>
    structuredClone({
      player: this.player,
      identityKey: this.identityKey,
      identityChain: this.chain,
      devices: this.devices,
      archive: this.archive,
      pending: this.pending,
    })

  // session is the login the next device comes in: the hub ties a browser's key to it.
  session = 'session-1'

  addDevice = async ({ password, ...d }: NewDevice): Promise<PlayerDevice> => {
    // The hub makes a recovery device only with the password.
    if (d.kind === 'recovery' && password !== PASSWORD_VALUE) throw new Error('the password is wrong')
    if (d.identityKey && !this.identityKey) {
      this.identityKey = d.identityKey
      this.chain = [{ identityKey: d.identityKey }]
    }
    const device: PlayerDevice = {
      ...d,
      id: `dev-${++this.next}`,
      createdAt: '0',
      // A browser names the login its key was signed for; otherwise the hub uses the login
      // this request came in on.
      sessionId: d.kind === 'browser' ? d.sessionId || this.session : undefined,
    }
    this.devices.push(device)
    if (d.wrap && this.archive) this.archive.wraps = { ...this.archive.wraps, [device.id]: d.wrap }
    if (d.pendingWrap && this.pending && this.pending.archiveVersion === d.pendingVersion)
      this.pending.wraps = { ...this.pending.wraps, [device.id]: d.pendingWrap }
    return device
  }

  removeDevice = async (r: Revocation): Promise<object> => {
    this.devices = this.devices
      .filter((d) => d.id !== r.id)
      .map((d) => ({
        ...d,
        endorsement: r.devices[d.id]!.endorsement,
        wrappedIdentity: r.devices[d.id]!.wrappedIdentity,
      }))
    this.chain = [...(this.chain ?? []), { identityKey: r.newIdentityKey, revokedDevice: r.id, signature: r.signature }]
    this.identityKey = r.newIdentityKey
    return {}
  }
}

function memoryLocal(): LocalKeys & { pins: Map<string, Pin> } {
  const devices = new Map<string, { id: string; privateKey: CryptoKey }>()
  const pins = new Map<string, Pin>()
  return {
    pins,
    device: async (p) => devices.get(p) ?? null,
    saveDevice: async (p, id, privateKey) => void devices.set(p, { id, privateKey }),
    pinned: (a) => pins.get(a) ?? null,
    pin: (a, pin) => void pins.set(a, pin),
  }
}

const ACCOUNT = 'alice@example.org'

// Browsers without passkeys get this browser's own key first.
function deps(hub: FakeHub, local = memoryLocal()): KeyDeps {
  return {
    api: hub,
    local,
    passkeys: {
      supported: async () => false,
      create: () => Promise.reject(new Error('no passkeys')),
      secret: () => Promise.reject(new Error('no passkeys')),
    },
  }
}

async function setUpPlayer() {
  const hub = new FakeHub()
  const here = deps(hub)
  await setUp(here, await loadKeys(here, ACCOUNT), 'This browser', 'session-1')
  return { hub, here }
}

// A phone whose passkey gives this secret.
function phone(secret: Uint8Array<ArrayBuffer>): KeyDeps['passkeys'] {
  return {
    supported: async () => true,
    create: async () => ({ credentialId: 'cred-1', secret }),
    secret: async () => ({ credentialId: 'cred-1', secret }),
  }
}

describe('the player keys', () => {
  it("sets up this browser's key, asking nothing, tied to its login session", async () => {
    const { hub, here } = await setUpPlayer()
    expect(hub.devices.map((d) => [d.kind, d.sessionId])).toEqual([['browser', 'session-1']])

    const state = await loadKeys(here, ACCOUNT)
    expect((await unlockHere(here, state))?.device.kind).toBe('browser')

    // Another browser cannot open them by itself.
    expect(await unlockHere(deps(hub), await loadKeys(deps(hub), ACCOUNT))).toBeNull()
  })

  it('adds the TV app a key this browser does not keep, tied to the TV session', async () => {
    const { hub, here } = await setUpPlayer()
    const state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!
    const pair = await newDeviceKey(true)
    const pub = await rawPublicKey(pair.publicKey)
    const id = await addRemoteBrowser(here, state, unlocked, 'PixelCloud TV app', 'tv-session', toBase64(pub))
    const tv = hub.devices.find((d) => d.id === id)!
    expect(tv).toMatchObject({ kind: 'browser', name: 'PixelCloud TV app', sessionId: 'tv-session' })
    expect(
      await verify(
        fromBase64(state.identity!),
        deviceMessage('user_1', 'browser', 'PixelCloud TV app', 'tv-session', pub, ''),
        fromBase64(tv.endorsement),
      ),
    ).toBe(true)
    expect((await here.local.device('user_1'))?.id).not.toBe(id)
  })

  it('opens the keys on any device with the phone once it is set up', async () => {
    const { hub, here } = await setUpPlayer()
    const secret = crypto.getRandomValues(new Uint8Array(32))
    const withPhone: KeyDeps = { ...here, passkeys: phone(secret) }
    const state = await loadKeys(withPhone, ACCOUNT)
    await addPasskey(withPhone, state, (await unlockHere(withPhone, state))!, 'Your phone')
    expect(hub.devices.map((d) => d.kind)).toEqual(['browser', 'passkey'])

    // In a hotel: no key in that browser, the phone opens them.
    const away: KeyDeps = { ...withPhone, local: memoryLocal() }
    const there = await loadKeys(away, ACCOUNT)
    expect(await unlockHere(away, there)).toBeNull()
    expect((await unlockWithPasskey(away, there)).device.kind).toBe('passkey')
  })

  it('opens the keys with a recovery code of an account that has one', async () => {
    const { hub, here } = await setUpPlayer()
    const state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!
    const code = newRecoveryCode()
    const identity = unlocked.identityPrivate
    const pair = await newDeviceKey(true)
    const publicKey = await rawPublicKey(pair.publicKey)
    hub.devices.push({
      id: 'code',
      name: 'Recovery code',
      kind: 'recovery',
      createdAt: '0',
      publicKey: toBase64(publicKey),
      sealedPrivate: toBase64(await sealPrivateKey(recoverySecret(code), pair.privateKey, 'user_1')),
      endorsement: toBase64(
        await sign(identity, deviceMessage('user_1', 'recovery', 'Recovery code', '', publicKey, '')),
      ),
      wrappedIdentity: toBase64(await wrapIdentity(publicKey, identity, 'user_1')),
    })

    const elsewhere = await loadKeys(deps(hub), ACCOUNT)
    expect((await unlockWithRecoveryCode(elsewhere, code)).device.kind).toBe('recovery')
    await expect(unlockWithRecoveryCode(elsewhere, newRecoveryCode())).rejects.toThrow('does not open')
  })

  it('opens the hub challenge with the recovery code and signs it with the identity key, binding the new password', async () => {
    const { hub, here } = await setUpPlayer()
    const state = await loadKeys(here, ACCOUNT)
    const identity = (await unlockHere(here, state))!.identityPrivate
    const code = newRecoveryCode()
    const pair = await newDeviceKey(true)
    const publicKey = await rawPublicKey(pair.publicKey)
    const device: PlayerDevice = {
      id: 'code',
      name: 'Recovery code',
      kind: 'recovery',
      createdAt: '0',
      publicKey: toBase64(publicKey),
      sealedPrivate: toBase64(await sealPrivateKey(recoverySecret(code), pair.privateKey, 'user_1')),
      endorsement: toBase64(
        await sign(identity, deviceMessage('user_1', 'recovery', 'Recovery code', '', publicKey, '')),
      ),
      wrappedIdentity: toBase64(await wrapIdentity(publicKey, identity, 'user_1')),
    }
    const sent = new Uint8Array(32).fill(7)
    const challenge = {
      player: 'user_1',
      identityKey: hub.identityKey!,
      device,
      wrappedChallenge: toBase64(await wrapRecoveryChallenge(publicKey, sent, 'user_1')),
    }

    const signed = await signRecovery(challenge, code, 'new-value')
    expect(fromBase64(signed.challenge)).toEqual(sent)
    const message = recoveryMessage('user_1', sent, 'new-value')
    expect(await verify(fromBase64(hub.identityKey!), message, fromBase64(signed.signature))).toBe(true)
    await expect(signRecovery(challenge, newRecoveryCode(), 'new-value')).rejects.toThrow('does not open')
  })

  it('gives a new device the data key of the sealed copy', async () => {
    const { hub, here } = await setUpPlayer()
    const dataKey = newDataKey()
    const mine = hub.devices.find((d) => d.kind === 'browser')!
    hub.archive = {
      copyVersion: '7',
      sealed: true,
      archiveVersion: '1',
      wraps: { [mine.id]: toBase64(await wrapDataKey(fromBase64(mine.publicKey), dataKey, 'user_1')) },
    }

    const state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!
    const other = memoryLocal()
    hub.session = 'session-2'
    await addThisBrowser(deps(hub, other), state, unlocked, 'Laptop', 'session-2')

    const added = hub.devices[hub.devices.length - 1]!
    const laptop = (await other.device('user_1'))!
    const opened = await unwrapDataKey(
      laptop.privateKey,
      fromBase64(added.publicKey),
      fromBase64(hub.archive.wraps![added.id]!),
      'user_1',
    )
    expect(opened).toEqual(dataKey)
  })

  it("gives a device added while a session runs the key of that session's next upload", async () => {
    const { hub, here } = await setUpPlayer()
    const nextKey = newDataKey()
    const mine = hub.devices.find((d) => d.kind === 'browser')!
    hub.pending = {
      archiveVersion: '2',
      wraps: { [mine.id]: toBase64(await wrapDataKey(fromBase64(mine.publicKey), nextKey, 'user_1')) },
    }

    const state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!
    const other = memoryLocal()
    hub.session = 'session-2'
    await addThisBrowser(deps(hub, other), state, unlocked, 'TV', 'session-2')

    const added = hub.devices[hub.devices.length - 1]!
    const tv = (await other.device('user_1'))!
    const opened = await unwrapDataKey(
      tv.privateKey,
      fromBase64(added.publicKey),
      fromBase64(hub.pending.wraps![added.id]!),
      'user_1',
    )
    expect(opened).toEqual(nextKey)
  })

  it("ties this browser's key to its new login, so another login does not take it for dead", async () => {
    const { hub, here } = await setUpPlayer()
    const old = (await unlockHere(here, await loadKeys(here, ACCOUNT)))!
    hub.session = 'session-2'

    const rebound = await rebindBrowser(here, ACCOUNT, old, 'This browser', 'session-2')

    const after = await loadKeys(here, ACCOUNT)
    expect(after.devices.map((d) => d.sessionId)).toEqual(['session-2'])
    expect(rebound.device.id).not.toBe(old.device.id)
    expect((await unlockHere(here, after))!.device.id).toBe(rebound.device.id)
    // Another browser's login sees this one alive.
    expect(await dropDeadBrowsers(here, ACCOUNT, rebound, (session) => session === 'session-2')).toBe(rebound)
  })

  it('revokes the keys of browsers whose login ended, and the device it opened signs after', async () => {
    const { hub, here } = await setUpPlayer()
    for (const session of ['session-2', 'session-3', 'session-4']) {
      const state = await loadKeys(here, ACCOUNT)
      hub.session = session
      await addThisBrowser(
        deps(hub, memoryLocal()),
        state,
        (await unlockHere(here, state))!,
        `Browser of ${session}`,
        session,
      )
    }
    const state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!
    const alive = new Set(['session-1', 'session-3'])

    const reopened = await dropDeadBrowsers(here, ACCOUNT, unlocked, (session) => alive.has(session))

    const after = await loadKeys(here, ACCOUNT)
    expect(after.devices.map((d) => d.sessionId).sort()).toEqual(['session-1', 'session-3'])
    hub.session = 'session-5'
    await addThisBrowser(deps(hub, memoryLocal()), after, reopened, 'New browser', 'session-5')
    expect((await loadKeys(here, ACCOUNT)).devices.map((d) => d.sessionId)).toContain('session-5')
    expect(await dropDeadBrowsers(here, ACCOUNT, reopened, () => true)).toBe(reopened)
  })

  it('follows the handover of a revocation from the key it pinned', async () => {
    const { hub, here } = await setUpPlayer()
    let state = await loadKeys(here, ACCOUNT)
    hub.session = 'session-2'
    await addThisBrowser(deps(hub, memoryLocal()), state, (await unlockHere(here, state))!, 'Laptop', 'session-2')
    state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!
    const first = hub.identityKey

    await revoke(here, state, unlocked, hub.devices[1]!.id)
    expect(hub.identityKey).not.toBe(first)

    // Another browser that pinned the first key follows the chain.
    const other = memoryLocal()
    other.pin(ACCOUNT, { player: 'user_1', identity: first! })
    const after = await loadKeys(deps(hub, other), ACCOUNT)
    expect(after.identity).toBe(hub.identityKey)
    expect(after.devices.map((d) => d.kind)).toEqual(['browser'])
    expect(other.pinned(ACCOUNT)?.identity).toBe(hub.identityKey)

    await expect(revoke(here, after, (await unlockHere(here, after))!, hub.devices[0]!.id)).rejects.toThrow(
      'last device',
    )
  })

  it('leaves out a device the identity key did not sign', async () => {
    const { hub, here } = await setUpPlayer()
    const stranger = await newIdentityKey()
    const pair = await newDeviceKey(false)
    const publicKey = await rawPublicKey(pair.publicKey)
    hub.devices.push({
      id: 'slipped-in',
      name: 'Not yours',
      kind: 'browser',
      createdAt: '0',
      publicKey: toBase64(publicKey),
      endorsement: toBase64(
        await sign(stranger.privateKey, deviceMessage('user_1', 'browser', 'Not yours', '', publicKey, '')),
      ),
      wrappedIdentity: toBase64(await wrapIdentity(publicKey, stranger.privateKey, 'user_1')),
    })

    const state = await loadKeys(here, ACCOUNT)
    expect(state.devices.map((d) => d.id)).not.toContain('slipped-in')
  })

  it('refuses an identity key the chain does not lead to', async () => {
    const { hub, here } = await setUpPlayer()
    const stranger = await newIdentityKey()
    const key = toBase64(await rawPublicKey(stranger.publicKey))
    hub.identityKey = key
    hub.chain = [{ identityKey: key }]

    await expect(loadKeys(here, ACCOUNT)).rejects.toThrow(KeysChangedError)
  })

  it("leaves out a browser's key the hub moved to another login", async () => {
    const { hub, here } = await setUpPlayer()
    hub.devices[0]!.sessionId = 'session-2'
    expect((await loadKeys(here, ACCOUNT)).devices).toEqual([])
  })

  it('catches a hub that names the player otherwise than the pin', async () => {
    const { hub, here } = await setUpPlayer()
    hub.player = 'user_2'
    await expect(loadKeys(here, ACCOUNT)).rejects.toThrow(KeysChangedError)
  })

  it('leaves out a device the hub renamed', async () => {
    const { hub, here } = await setUpPlayer()
    const state = await loadKeys(here, ACCOUNT)
    hub.session = 'session-2'
    await addThisBrowser(deps(hub, memoryLocal()), state, (await unlockHere(here, state))!, 'Laptop', 'session-2')
    hub.devices[1]!.name = 'This browser'
    expect((await loadKeys(here, ACCOUNT)).devices.map((d) => d.name)).toEqual(['This browser'])
  })

  it('reads a recovery code back however it is typed', () => {
    const code = newRecoveryCode()
    expect(code).toMatch(/^([0-9A-Z]{4}-){7}[0-9A-Z]{4}$/)
    const typed = ` ${code.toLowerCase().replace(/-/g, ' ')} `.replace(/0/g, 'o')
    expect(recoverySecret(typed)).toEqual(recoverySecret(code))
    expect(() => recoverySecret('short')).toThrow('32 characters')
  })

  it('makes the keys at the first login and opens them with the password anywhere', async () => {
    const hub = new FakeHub()
    const here = deps(hub)
    await setUpWithPassword(here, await loadKeys(here, ACCOUNT), 'hunter22', 'Chrome on Linux', 'session-1')
    expect(hub.devices.map((d) => d.kind)).toEqual(['password', 'browser'])

    // A reload: this browser opens them without the password.
    expect((await unlockHere(here, await loadKeys(here, ACCOUNT)))?.device.kind).toBe('browser')

    // Another device: the password opens them, a wrong one does not.
    const there = await loadKeys(deps(hub), ACCOUNT)
    expect(await unlockWithPassword(there, 'wrong-pass')).toBeNull()
    expect((await unlockWithPassword(there, 'hunter22'))?.device.kind).toBe('password')
  })

  it('gives keys made before a key the password seals', async () => {
    const { hub, here } = await setUpPlayer()
    const state = await loadKeys(here, ACCOUNT)
    await addPassword(here, state, (await unlockHere(here, state))!, 'hunter22')
    const there = await loadKeys(deps(hub), ACCOUNT)
    expect((await unlockWithPassword(there, 'hunter22'))?.device.kind).toBe('password')
  })

  it("replaces the password's key and adds the recovery file's", async () => {
    const hub = new FakeHub()
    const here = deps(hub)
    await setUpWithPassword(here, await loadKeys(here, ACCOUNT), 'old-pass1', 'Chrome on Linux', 'session-1')
    let state = await loadKeys(here, ACCOUNT)
    const unlocked = (await unlockHere(here, state))!

    const code = newRecoveryCode()
    await addRecovery(here, state, unlocked, code, PASSWORD_VALUE)
    await replacePassword(here, ACCOUNT, unlocked, 'new-pass1')

    state = await loadKeys(deps(hub), ACCOUNT)
    expect(state.devices.map((d) => d.kind).sort()).toEqual(['browser', 'password', 'recovery'])
    expect(await unlockWithPassword(state, 'old-pass1')).toBeNull()
    expect((await unlockWithPassword(state, 'new-pass1'))?.device.kind).toBe('password')
    expect((await unlockWithRecoveryCode(state, code)).device.kind).toBe('recovery')
  })

  // A password reset by email: only a browser that holds a key moves the saves to the new
  // password; another leaves the keys as they are.
  it("reseals the password's key after a reset by email, in a browser that holds a key", async () => {
    const hub = new FakeHub()
    const here = deps(hub)
    await setUpWithPassword(here, await loadKeys(here, ACCOUNT), 'old-pass1', 'Chrome on Linux', 'session-1')

    expect(await resealAfterReset(here, ACCOUNT, 'new-pass1')).toBe(true)

    const state = await loadKeys(deps(hub), ACCOUNT)
    expect(await unlockWithPassword(state, 'old-pass1')).toBeNull()
    expect((await unlockWithPassword(state, 'new-pass1'))?.device.kind).toBe('password')
  })

  it('leaves the keys alone after a reset by email in a browser without a key', async () => {
    const hub = new FakeHub()
    await setUpWithPassword(deps(hub), await loadKeys(deps(hub), ACCOUNT), 'old-pass1', 'Chrome on Linux', 'session-1')
    const elsewhere = deps(hub)
    const before = (await loadKeys(elsewhere, ACCOUNT)).devices.map((d) => d.id)

    expect(await resealAfterReset(elsewhere, ACCOUNT, 'new-pass1')).toBe(false)

    const state = await loadKeys(elsewhere, ACCOUNT)
    expect(state.devices.map((d) => d.id)).toEqual(before)
    expect((await unlockWithPassword(state, 'old-pass1'))?.device.kind).toBe('password')
  })

  it('makes a new recovery file in place of the old one', async () => {
    const hub = new FakeHub()
    const here = deps(hub)
    await setUpWithPassword(here, await loadKeys(here, ACCOUNT), 'pass-word1', 'Chrome on Linux', 'session-1')
    let state = await loadKeys(here, ACCOUNT)
    const first = newRecoveryCode()
    await expect(addRecovery(here, state, (await unlockHere(here, state))!, first, 'wrong')).rejects.toThrow('password')
    await addRecovery(here, state, (await unlockHere(here, state))!, first, PASSWORD_VALUE)

    state = await loadKeys(here, ACCOUNT)
    const second = newRecoveryCode()
    await addRecovery(here, state, (await unlockHere(here, state))!, second, PASSWORD_VALUE)

    state = await loadKeys(deps(hub), ACCOUNT)
    expect(state.devices.filter((d) => d.kind === 'recovery')).toHaveLength(1)
    await expect(unlockWithRecoveryCode(state, first)).rejects.toThrow('does not open')
    expect((await unlockWithRecoveryCode(state, second)).device.kind).toBe('recovery')
  })
})
