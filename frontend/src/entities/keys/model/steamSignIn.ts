import type { PlayerDevice, SteamSignIn } from '@/shared/api/keys'
import { fromBase64, newDataKey, toBase64, unwrapSignInKey, wrapSignInKey } from '../lib/crypto'
import type { Unlocked } from './manager'

// The player's Steam sign-in: the files Steam keeps it in, apart from the player's
// data. Only a station the owner trusts gets it, and its Steam renews it; the browser seals each
// sign-in under a new key wrapped for every device, so the hub keeps only what it cannot open.

// SignInFiles are the sign-in's files by their path in the player's Steam directory, base64;
// station-node — steamSignInFiles names them.
export type SignInFiles = Record<string, string>

const NONCE_SIZE = 12

// The version is sealed in: a sealed sign-in does not pass for another version's.
const signInData = (player: string, version: string) =>
  new TextEncoder().encode(`pixel-cloud steam sign-in v1\n${player}\n${version}`)

async function aes(key: Uint8Array<ArrayBuffer>, usage: KeyUsage) {
  return crypto.subtle.importKey('raw', key, 'AES-GCM', false, [usage])
}

// openSignIn opens the player's sign-in with this device; undefined when there is none or this
// device has no wrap of it: the station then shows Steam's own sign-in.
export async function openSignIn(
  signIn: SteamSignIn | undefined,
  unlocked: Unlocked,
  player: string,
): Promise<SignInFiles | undefined> {
  const mine = signIn?.wraps?.[unlocked.device.id]
  if (!signIn || !mine) return undefined
  const key = await unwrapSignInKey(
    unlocked.devicePrivate,
    fromBase64(unlocked.device.publicKey),
    fromBase64(mine),
    player,
  )
  const sealed = fromBase64(signIn.sealed)
  const plain = await crypto.subtle.decrypt(
    { name: 'AES-GCM', iv: sealed.slice(0, NONCE_SIZE), additionalData: signInData(player, signIn.version) },
    await aes(key, 'decrypt'),
    sealed.slice(NONCE_SIZE),
  )
  return JSON.parse(new TextDecoder().decode(plain)) as SignInFiles
}

// sealSignIn seals the files under a new key, wrapped for each device.
export async function sealSignIn(files: SignInFiles, devices: PlayerDevice[], player: string, version: string) {
  const key = newDataKey()
  const nonce = crypto.getRandomValues(new Uint8Array(NONCE_SIZE))
  const body = new TextEncoder().encode(JSON.stringify(files))
  const sealed = new Uint8Array(
    await crypto.subtle.encrypt(
      { name: 'AES-GCM', iv: nonce, additionalData: signInData(player, version) },
      await aes(key, 'encrypt'),
      body,
    ),
  )
  const out = new Uint8Array(NONCE_SIZE + sealed.length)
  out.set(nonce)
  out.set(sealed, NONCE_SIZE)
  const wraps: Record<string, string> = {}
  for (const d of devices) wraps[d.id] = toBase64(await wrapSignInKey(fromBase64(d.publicKey), key, player))
  return { version, sealed: toBase64(out), wraps }
}

// keepSignIn seals a sign-in a trusted station's Steam renewed for the player's devices as the hub
// has them now, newer than the hub's: any connection of the session may bring it, also one after a
// reconnect or a reload of the page, which gave the station no keys.
export async function keepSignIn(
  files: SignInFiles,
  state: { player: string; devices: PlayerDevice[]; keys: { steamSignIn?: SteamSignIn } },
  setSignIn: (signIn: SteamSignIn) => Promise<unknown>,
  now = Date.now(),
): Promise<void> {
  const version = Math.max(Number(state.keys.steamSignIn?.version ?? 0) + 1, now)
  await setSignIn(await sealSignIn(files, state.devices, state.player, String(version)))
}

// rewrapSignIn gives a new device the sign-in's key: this device opens it. Undefined without one.
export async function rewrapSignIn(
  signIn: SteamSignIn | undefined,
  unlocked: Unlocked,
  player: string,
  devicePublic: string,
) {
  const mine = signIn?.wraps?.[unlocked.device.id]
  if (!signIn || !mine) return undefined
  const key = await unwrapSignInKey(
    unlocked.devicePrivate,
    fromBase64(unlocked.device.publicKey),
    fromBase64(mine),
    player,
  )
  return { version: signIn.version, wrap: toBase64(await wrapSignInKey(fromBase64(devicePublic), key, player)) }
}
