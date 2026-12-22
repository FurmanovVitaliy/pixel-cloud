import type { PlayerDevice, RecoveryChallenge } from '@/shared/api/keys'
import {
  fromBase64,
  openPrivateKey,
  openWithPassword,
  recoveryMessage,
  sign,
  toBase64,
  unwrapIdentity,
  unwrapRecoveryChallenge,
  verify,
} from '../lib/crypto'
import { recoverySecret } from '../lib/recovery'
import { KeysChangedError, type KeyDeps, type KeyState } from './keyState'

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
