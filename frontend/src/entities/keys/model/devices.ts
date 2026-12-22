import type { DeviceKind, NewDevice } from '@/shared/api/keys'
import {
  deviceMessage,
  fromBase64,
  newDeviceKey,
  newIdentityKey,
  rawPublicKey,
  sealPrivateKey,
  sealWithPassword,
  sign,
  toBase64,
  unwrapDataKey,
  wrapDataKey,
  wrapIdentity,
} from '../lib/crypto'
import type { KeyDeps, KeyState } from './keyState'
import { rewrapSignIn } from './steamSignIn'
import type { Unlocked } from './unlock'

// A device about to be added: its request, and what this browser keeps of it.
export interface Made {
  request: NewDevice
  privateKey: CryptoKey
}

// session is the login session a browser's key is made in: the hub ties the key to it, and the
// identity key signs it.
export async function makeDevice(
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
export async function withCopyWrap(state: KeyState, unlocked: Unlocked | null, made: Made): Promise<NewDevice> {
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

// The login password: logging in opens the player's saves on any device,
// asking nothing more. The password seals a device's private key; this browser keeps a key of its
// own too, so a reload needs no password.

const PASSWORD_DEVICE = 'Your password'

export async function makePasswordDevice(
  player: string,
  identityPrivate: CryptoKey,
  password: string,
): Promise<NewDevice> {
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
