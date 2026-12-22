import type { NewDevice, PlayerDevice, PlayerKeys, Revocation } from '@/shared/api/keys'
import { deviceMessage, fromBase64, revokeMessage, verify } from '../lib/crypto'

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
