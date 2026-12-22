import type { Revocation } from '@/shared/api/keys'
import {
  deviceMessage,
  fromBase64,
  newIdentityKey,
  rawPublicKey,
  revokeMessage,
  sign,
  toBase64,
  wrapIdentity,
} from '../lib/crypto'
import { recoverySecret } from '../lib/recovery'
import { addThisBrowser, makeDevice, makePasswordDevice, withCopyWrap } from './devices'
import { KeysChangedError, loadKeys, type KeyDeps, type KeyState } from './keyState'
import { openIdentity, unlockHere, type Unlocked } from './unlock'

// Revoking a device hands over to a new identity key; these keep the player's devices in step
// with what is alive and with the password.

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
