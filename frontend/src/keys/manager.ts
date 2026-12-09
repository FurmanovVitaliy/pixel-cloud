import type { DeviceKind, NewDevice, PlayerDevice, PlayerKeys, RecoveryChallenge, Revocation } from '../api/keys'
import {
  deviceMessage,
  fromBase64,
  newDeviceKey,
  newIdentityKey,
  openPrivateKey,
  openWithPassword,
  rawPublicKey,
  recoveryMessage,
  unwrapRecoveryChallenge,
  revokeMessage,
  sealPrivateKey,
  sealWithPassword,
  sign,
  toBase64,
  unwrapDataKey,
  unwrapIdentity,
  verify,
  wrapDataKey,
  wrapIdentity,
} from './crypto'
import { recoverySecret } from './recovery'
import { rewrapSignIn } from './steamSignIn'

// The player's keys in the browser: the browser checks what the hub says of them
// before it trusts any of it. The identity key the player's browser pinned leads by the chain of
// signed handovers to the current one, and only the devices that key signed count; the browser
// wraps data keys for those alone, so the hub cannot slip a device in.

interface KeysApi {
  get(): Promise<PlayerKeys>
  addDevice(device: NewDevice): Promise<PlayerDevice>
  removeDevice(revocation: Revocation): Promise<object>
}

// LocalKeys is what this browser keeps of the player's keys: its own device key, which it cannot
// export, and the identity key it pinned. The pin goes by the account logged in here, not by the
// player's name the hub gives, and keeps that name: a hub that names the player otherwise is
// caught.
export interface Pin {
  player: string
  identity: string
}

export interface LocalKeys {
  device(player: string): Promise<{ id: string; privateKey: CryptoKey } | null>
  saveDevice(player: string, id: string, privateKey: CryptoKey): Promise<void>
  pinned(account: string): Pin | null
  pin(account: string, pin: Pin): void
}

// Passkeys gives a secret from a passkey's PRF: of a new passkey, or of one of the given ones. A new
// passkey is shown in the player's password manager under account, their login.
export interface Passkeys {
  supported(): Promise<boolean>
  create(account: string): Promise<{ credentialId: string; secret: Uint8Array<ArrayBuffer> }>
  secret(credentialIds: string[]): Promise<{ credentialId: string; secret: Uint8Array<ArrayBuffer> }>
}

export interface KeyDeps {
  api: KeysApi
  local: LocalKeys
  passkeys: Passkeys
}

// KeyState is what the browser makes of the hub's answer.
export interface KeyState {
  keys: PlayerKeys
  // account is the login of this browser the pin goes by; player the name the keys are bound to.
  account: string
  player: string
  // identity is the current identity key once its chain checks out; null before the first device.
  identity: string | null
  // devices are those the identity key signed.
  devices: PlayerDevice[]
}

export class KeysChangedError extends Error {
  constructor() {
    super(
      'The keys of your account changed in a way this browser cannot check. Do not play until the owner looks into it.',
    )
    this.name = 'KeysChangedError'
  }
}

// checkChain follows the identity keys from the first to the current one, each handover signed
// by the key before it, and gives the current key; the key this browser pinned must be on it.
async function checkChain(keys: PlayerKeys, pinned: string | null): Promise<string | null> {
  const chain = keys.identityChain ?? []
  if (chain.length === 0) {
    if (keys.identityKey || (keys.devices?.length ?? 0) > 0 || pinned) throw new KeysChangedError()
    return null
  }
  const first = chain[0]
  if (!first || first.signature || first.revokedDevice) throw new KeysChangedError()
  for (let i = 1; i < chain.length; i++) {
    const link = chain[i]
    const prev = chain[i - 1]
    if (!link || !prev) throw new KeysChangedError()
    const message = revokeMessage(keys.player, link.revokedDevice ?? '', fromBase64(link.identityKey))
    if (!link.signature || !(await verify(fromBase64(prev.identityKey), message, fromBase64(link.signature)))) {
      throw new KeysChangedError()
    }
  }
  const current = chain[chain.length - 1]?.identityKey ?? null
  if (!current || current !== keys.identityKey) throw new KeysChangedError()
  if (pinned && !chain.some((link) => link.identityKey === pinned)) throw new KeysChangedError()
  return current
}

const signedBy = async (player: string, identity: string, d: PlayerDevice) =>
  verify(
    fromBase64(identity),
    deviceMessage(player, d.kind, d.name, d.sessionId ?? '', fromBase64(d.publicKey), d.credentialId ?? ''),
    fromBase64(d.endorsement),
  )

// loadKeys asks the hub for the keys of the player logged in here as account, checks them and
// pins the current identity key.
export async function loadKeys(deps: KeyDeps, account: string): Promise<KeyState> {
  const keys = await deps.api.get()
  const player = keys.player
  const pinned = deps.local.pinned(account)
  if (pinned && pinned.player !== player) throw new KeysChangedError()
  const identity = await checkChain(keys, pinned?.identity ?? null)
  const devices: PlayerDevice[] = []
  if (identity) {
    for (const d of keys.devices ?? []) if (await signedBy(player, identity, d)) devices.push(d)
    deps.local.pin(account, { player, identity })
  }
  return { keys, account, player, identity, devices }
}

// Unlocked is a device of the player opened in this tab: its private key and the identity key's.
// Neither leaves the tab's memory.
export interface Unlocked {
  player: string
  device: PlayerDevice
  devicePrivate: CryptoKey
  identityPrivate: CryptoKey
}

// The check an opened identity key signs: it must be the current one, not an older key the hub
// wrapped for the device.
const openedCheck = new TextEncoder().encode('pixel-cloud identity check')

export async function openIdentity(
  state: KeyState,
  device: PlayerDevice,
  devicePrivate: CryptoKey,
): Promise<CryptoKey> {
  const identityPrivate = await unwrapIdentity(
    devicePrivate,
    fromBase64(device.publicKey),
    fromBase64(device.wrappedIdentity),
    state.player,
  )
  if (
    !state.identity ||
    !(await verify(fromBase64(state.identity), openedCheck, await sign(identityPrivate, openedCheck)))
  ) {
    throw new KeysChangedError()
  }
  return identityPrivate
}

async function open(state: KeyState, device: PlayerDevice, devicePrivate: CryptoKey): Promise<Unlocked> {
  return {
    player: state.player,
    device,
    devicePrivate,
    identityPrivate: await openIdentity(state, device, devicePrivate),
  }
}

// unlockHere opens the device this browser keeps, if the player still has it.
export async function unlockHere(deps: KeyDeps, state: KeyState): Promise<Unlocked | null> {
  const local = await deps.local.device(state.player)
  const device = local && state.devices.find((d) => d.id === local.id)
  return device ? open(state, device, local.privateKey) : null
}

export async function unlockWithPasskey(deps: KeyDeps, state: KeyState): Promise<Unlocked> {
  const passkeys = state.devices.filter((d) => d.kind === 'passkey')
  if (passkeys.length === 0) throw new Error('Your account has no passkey.')
  const { credentialId, secret } = await deps.passkeys.secret(passkeys.map((d) => d.credentialId ?? ''))
  const device = passkeys.find((d) => d.credentialId === credentialId)
  if (!device?.sealedPrivate) throw new Error('This passkey is not one of your account.')
  return open(state, device, await openPrivateKey(secret, fromBase64(device.sealedPrivate), state.player))
}

export async function unlockWithRecoveryCode(state: KeyState, code: string): Promise<Unlocked> {
  const device = state.devices.find((d) => d.kind === 'recovery')
  if (!device?.sealedPrivate) throw new Error('Your account has no recovery code.')
  try {
    return await open(
      state,
      device,
      await openPrivateKey(recoverySecret(code), fromBase64(device.sealedPrivate), state.player),
    )
  } catch {
    throw new Error('This recovery code does not open your keys.')
  }
}

// signRecovery opens the recovery device with the code, with it the hub's challenge and the
// identity key, and signs the challenge and the new login value: the hub resets the
// password on them. Only the recovery file opens the challenge, not any device of the player.
export async function signRecovery(
  challenge: RecoveryChallenge,
  code: string,
  newPassword: string,
): Promise<{ challenge: string; signature: string }> {
  const state: KeyState = {
    keys: { player: challenge.player },
    account: '',
    player: challenge.player,
    identity: challenge.identityKey,
    devices: [challenge.device],
  }
  const unlocked = await unlockWithRecoveryCode(state, code)
  const opened = await unwrapRecoveryChallenge(
    unlocked.devicePrivate,
    fromBase64(challenge.device.publicKey),
    fromBase64(challenge.wrappedChallenge),
    challenge.player,
  )
  const signature = await sign(unlocked.identityPrivate, recoveryMessage(challenge.player, opened, newPassword))
  return { challenge: toBase64(opened), signature: toBase64(signature) }
}

// A device about to be added: its request, and what this browser keeps of it.
interface Made {
  request: NewDevice
  privateKey: CryptoKey
}

// session is the login session a browser's key is made in: the hub ties the key to it, and the
// identity key signs it.
async function makeDevice(
  player: string,
  name: string,
  kind: DeviceKind,
  identityPrivate: CryptoKey,
  secret?: { value: Uint8Array<ArrayBuffer>; credentialId?: string },
  session = '',
): Promise<Made> {
  const pair = await newDeviceKey(kind !== 'browser')
  const publicKey = await rawPublicKey(pair.publicKey)
  const credentialId = secret?.credentialId ?? ''
  const request: NewDevice = {
    name,
    kind,
    publicKey: toBase64(publicKey),
    endorsement: toBase64(
      await sign(identityPrivate, deviceMessage(player, kind, name, session, publicKey, credentialId)),
    ),
    wrappedIdentity: toBase64(await wrapIdentity(publicKey, identityPrivate, player)),
  }
  if (credentialId) request.credentialId = credentialId
  if (secret) request.sealedPrivate = toBase64(await sealPrivateKey(secret.value, pair.privateKey, player))
  return { request, privateKey: pair.privateKey }
}

// withCopyWrap gives a sealed copy's data key to the new device: this device opens it.
async function withCopyWrap(state: KeyState, unlocked: Unlocked | null, made: Made): Promise<NewDevice> {
  const archive = state.keys.archive
  if (!archive?.sealed) return unlocked ? withSignInWrap(state, unlocked, made.request) : made.request
  const mine = unlocked && archive.wraps?.[unlocked.device.id]
  if (!unlocked || !mine) throw new Error('This device cannot open your saved data, so it cannot add another.')
  const dataKey = await unwrapDataKey(
    unlocked.devicePrivate,
    fromBase64(unlocked.device.publicKey),
    fromBase64(mine),
    state.player,
  )
  const wrap = await wrapDataKey(fromBase64(made.request.publicKey), dataKey, state.player)
  return withSignInWrap(state, unlocked, { ...made.request, copyVersion: archive.copyVersion, wrap: toBase64(wrap) })
}

// withPendingWrap gives the new device the data key of the running session's next upload, when
// this device opens it: else what that session uploads would not open on the new one.
async function withPendingWrap(state: KeyState, unlocked: Unlocked, request: NewDevice): Promise<NewDevice> {
  const pending = state.keys.pending
  const mine = pending?.wraps?.[unlocked.device.id]
  if (!pending || !mine) return request
  const dataKey = await unwrapDataKey(
    unlocked.devicePrivate,
    fromBase64(unlocked.device.publicKey),
    fromBase64(mine),
    state.player,
  )
  const wrap = await wrapDataKey(fromBase64(request.publicKey), dataKey, state.player)
  return { ...request, pendingVersion: pending.archiveVersion, pendingWrap: toBase64(wrap) }
}

// withSignInWrap gives the new device the Steam sign-in's key too, when this device opens it: a
// device without it signs in to Steam by QR once.
async function withSignInWrap(state: KeyState, unlocked: Unlocked, request: NewDevice): Promise<NewDevice> {
  const given = await rewrapSignIn(state.keys.steamSignIn, unlocked, state.player, request.publicKey).catch(
    () => undefined,
  )
  const withPending = await withPendingWrap(state, unlocked, request).catch(() => request)
  return given ? { ...withPending, steamSignInVersion: given.version, steamSignInWrap: given.wrap } : withPending
}

// setUp makes the player's keys the first time, without asking anything: the identity key and
// this browser's own key, tied to the login session it is made in. The passkey that opens them
// elsewhere comes later, from the player's phone (addPasskey).
export async function setUp(deps: KeyDeps, state: KeyState, deviceName: string, session: string): Promise<void> {
  if (state.identity) throw new Error('Your account has keys already.')
  const identity = await newIdentityKey()
  const identityKey = toBase64(await rawPublicKey(identity.publicKey))
  const made = await makeDevice(state.player, deviceName, 'browser', identity.privateKey, undefined, session)
  const added = await deps.api.addDevice({ ...made.request, identityKey })
  await deps.local.saveDevice(state.player, added.id, made.privateKey)
  deps.local.pin(state.account, { player: state.player, identity: identityKey })
}

// addThisBrowser adds this browser's own key, opened from an unlocked device, tied to the login
// session it is made in.
export async function addThisBrowser(
  deps: KeyDeps,
  state: KeyState,
  unlocked: Unlocked,
  name: string,
  session = '',
): Promise<void> {
  const made = await makeDevice(state.player, name, 'browser', unlocked.identityPrivate, undefined, session)
  const added = await deps.api.addDevice(await withCopyWrap(state, unlocked, made))
  await deps.local.saveDevice(state.player, added.id, made.privateKey)
}

// addRemoteBrowser adds a device whose key already exists somewhere else (the TV app).
// This browser wraps the player's keys for that public key and does not keep the private one.
// session is the TV's own login, which the hub ties the key to.
export async function addRemoteBrowser(
  deps: KeyDeps,
  state: KeyState,
  unlocked: Unlocked,
  name: string,
  session: string,
  publicKeyB64: string,
): Promise<string> {
  const publicKey = fromBase64(publicKeyB64)
  if (publicKey.length !== 65 || publicKey[0] !== 0x04)
    throw new Error('The TV sent a key this browser does not understand.')
  const request: NewDevice = {
    name,
    kind: 'browser',
    publicKey: toBase64(publicKey),
    sessionId: session,
    endorsement: toBase64(
      await sign(unlocked.identityPrivate, deviceMessage(state.player, 'browser', name, session, publicKey, '')),
    ),
    wrappedIdentity: toBase64(await wrapIdentity(publicKey, unlocked.identityPrivate, state.player)),
  }
  const added = await deps.api.addDevice(
    await withCopyWrap(state, unlocked, { request, privateKey: unlocked.devicePrivate }),
  )
  return added.id
}

// addPasskey adds a new passkey, from an unlocked device.
export async function addPasskey(deps: KeyDeps, state: KeyState, unlocked: Unlocked, name: string): Promise<void> {
  const passkey = await deps.passkeys.create(state.account)
  const made = await makeDevice(state.player, name, 'passkey', unlocked.identityPrivate, {
    value: passkey.secret,
    credentialId: passkey.credentialId,
  })
  await deps.api.addDevice(await withCopyWrap(state, unlocked, made))
}

// revoke takes a device out and hands over to a new identity key, as the revoked device knows the
// current one: the new key signs every staying device and is wrapped for it.
export async function revoke(deps: KeyDeps, state: KeyState, unlocked: Unlocked, deviceId: string): Promise<void> {
  const staying = state.devices.filter((d) => d.id !== deviceId)
  if (staying.length === state.devices.length) throw new Error('No such device.')
  if (staying.length === 0) throw new Error('Your last device stays: without one your data opens no more.')
  const next = await newIdentityKey()
  const nextKey = await rawPublicKey(next.publicKey)
  const devices: Revocation['devices'] = {}
  for (const d of staying) {
    const publicKey = fromBase64(d.publicKey)
    devices[d.id] = {
      endorsement: toBase64(
        await sign(
          next.privateKey,
          deviceMessage(state.player, d.kind, d.name, d.sessionId ?? '', publicKey, d.credentialId ?? ''),
        ),
      ),
      wrappedIdentity: toBase64(await wrapIdentity(publicKey, next.privateKey, state.player)),
    }
  }
  const signature = await sign(unlocked.identityPrivate, revokeMessage(state.player, deviceId, nextKey))
  await deps.api.removeDevice({
    id: deviceId,
    signature: toBase64(signature),
    newIdentityKey: toBase64(nextKey),
    devices,
  })
  deps.local.pin(state.account, { player: state.player, identity: toBase64(nextKey) })
}

// The login password: logging in opens the player's saves on any device,
// asking nothing more. The password seals a device's private key; this browser keeps a key of its
// own too, so a reload needs no password.

const PASSWORD_DEVICE = 'Your password'

async function makePasswordDevice(player: string, identityPrivate: CryptoKey, password: string): Promise<NewDevice> {
  const pair = await newDeviceKey(true)
  const publicKey = await rawPublicKey(pair.publicKey)
  return {
    name: PASSWORD_DEVICE,
    kind: 'password',
    publicKey: toBase64(publicKey),
    sealedPrivate: toBase64(await sealWithPassword(password, pair.privateKey, player)),
    endorsement: toBase64(
      await sign(identityPrivate, deviceMessage(player, 'password', PASSWORD_DEVICE, '', publicKey, '')),
    ),
    wrappedIdentity: toBase64(await wrapIdentity(publicKey, identityPrivate, player)),
  }
}

// setUpWithPassword makes the player's keys the first time, at a login: the identity key, the key
// the password seals and this browser's own key, tied to the login session.
export async function setUpWithPassword(
  deps: KeyDeps,
  state: KeyState,
  password: string,
  deviceName: string,
  session: string,
): Promise<void> {
  if (state.identity) throw new Error('Your account has keys already.')
  const identity = await newIdentityKey()
  const identityKey = toBase64(await rawPublicKey(identity.publicKey))
  await deps.api.addDevice({ ...(await makePasswordDevice(state.player, identity.privateKey, password)), identityKey })
  const made = await makeDevice(state.player, deviceName, 'browser', identity.privateKey, undefined, session)
  const added = await deps.api.addDevice(made.request)
  await deps.local.saveDevice(state.player, added.id, made.privateKey)
  deps.local.pin(state.account, { player: state.player, identity: identityKey })
}

// unlockWithPassword opens the keys with the login password; null when the player has no key the
// password seals.
export async function unlockWithPassword(state: KeyState, password: string): Promise<Unlocked | null> {
  const device = state.devices.find((d) => d.kind === 'password')
  if (!device?.sealedPrivate) return null
  try {
    return await open(state, device, await openWithPassword(password, fromBase64(device.sealedPrivate), state.player))
  } catch {
    return null // a password changed since: the browser's key may still open them
  }
}

// addPassword gives the keys, opened here, a key the password seals: an account whose keys were
// made before the password opened them.
export async function addPassword(deps: KeyDeps, state: KeyState, unlocked: Unlocked, password: string): Promise<void> {
  await deps.api.addDevice(
    await withCopyWrap(state, unlocked, {
      request: await makePasswordDevice(state.player, unlocked.identityPrivate, password),
      privateKey: unlocked.devicePrivate,
    }),
  )
}

// addRecovery gives the keys, opened here, a key the recovery file's key seals, in place of an
// older file's: that file opens nothing any more.
// password is the login value of the player's password: the hub makes a recovery device only with
// it.
export async function addRecovery(
  deps: KeyDeps,
  state: KeyState,
  unlocked: Unlocked,
  code: string,
  password: string,
): Promise<void> {
  const old = state.devices.filter((d) => d.kind === 'recovery').map((d) => d.id)
  const made = await makeDevice(state.player, 'Recovery file', 'recovery', unlocked.identityPrivate, {
    value: recoverySecret(code),
  })
  await deps.api.addDevice({ ...(await withCopyWrap(state, unlocked, made)), password })
  await revokeAll(deps, state.account, unlocked, old)
}

// revokeAll revokes the devices one by one, reading the keys again between: each revocation hands
// over to a new identity key.
async function revokeAll(deps: KeyDeps, account: string, unlocked: Unlocked, ids: string[]): Promise<void> {
  for (const id of ids) {
    const state = await loadKeys(deps, account)
    const current = state.devices.find((d) => d.id === unlocked.device.id)
    if (!current) throw new KeysChangedError()
    const reopened = {
      ...unlocked,
      device: current,
      identityPrivate: await openIdentity(state, current, unlocked.devicePrivate),
    }
    await revoke(deps, state, reopened, id)
  }
}

// dropDeadBrowsers revokes the keys of the player's other browsers whose login has ended: a
// browser's key is tied to its login session, and an ended one never comes back to it, so the
// player's devices do not pile up to the hub's limit. It gives the device opened anew:
// each revocation hands over to a new identity key.
export async function dropDeadBrowsers(
  deps: KeyDeps,
  account: string,
  unlocked: Unlocked,
  alive: (session: string) => boolean,
): Promise<Unlocked> {
  const state = await loadKeys(deps, account)
  const dead = state.devices
    .filter((d) => d.kind === 'browser' && d.id !== unlocked.device.id && !alive(d.sessionId ?? ''))
    .map((d) => d.id)
  if (dead.length === 0) return unlocked
  await revokeAll(deps, account, unlocked, dead)
  const after = await loadKeys(deps, account)
  const current = after.devices.find((d) => d.id === unlocked.device.id)
  if (!current) throw new KeysChangedError()
  return { ...unlocked, device: current, identityPrivate: await openIdentity(after, current, unlocked.devicePrivate) }
}

// rebindBrowser ties this browser's key to the login it is in now: a key made in an earlier login
// stays with the browser across logins, and that login's end made it look dead to the player's
// other browsers, which revoked it. This browser gets a key of the login and revokes its
// old one; it gives the device opened anew.
export async function rebindBrowser(
  deps: KeyDeps,
  account: string,
  unlocked: Unlocked,
  name: string,
  session: string,
): Promise<Unlocked> {
  await addThisBrowser(deps, await loadKeys(deps, account), unlocked, name, session)
  const fresh = await unlockHere(deps, await loadKeys(deps, account))
  if (!fresh) throw new KeysChangedError()
  await revokeAll(deps, account, fresh, [unlocked.device.id])
  const after = await loadKeys(deps, account)
  const current = after.devices.find((d) => d.id === fresh.device.id)
  if (!current) throw new KeysChangedError()
  return { ...fresh, device: current, identityPrivate: await openIdentity(after, current, fresh.devicePrivate) }
}

// replacePassword gives the keys a key the new password seals and revokes the old password's.
export async function replacePassword(
  deps: KeyDeps,
  account: string,
  unlocked: Unlocked,
  password: string,
): Promise<void> {
  const state = await loadKeys(deps, account)
  const old = state.devices.filter((d) => d.kind === 'password').map((d) => d.id)
  await deps.api.addDevice(
    await withCopyWrap(state, unlocked, {
      request: await makePasswordDevice(state.player, unlocked.identityPrivate, password),
      privateKey: unlocked.devicePrivate,
    }),
  )
  await revokeAll(deps, account, unlocked, old)
}

// resealAfterReset moves the keys to a password reset by email: a browser that holds a
// key seals one with the new password in place of the old one's and answers true. Another browser
// changes nothing: the server cannot open the saves, only that browser or the recovery file can.
export async function resealAfterReset(deps: KeyDeps, account: string, password: string): Promise<boolean> {
  const state = await loadKeys(deps, account)
  if (!state.identity) return false
  const unlocked = await unlockHere(deps, state)
  if (!unlocked) return false
  await replacePassword(deps, account, unlocked, password)
  return true
}
