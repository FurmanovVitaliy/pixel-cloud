// The player's keys in the browser, the mirror of common/trust — playerdata.go:
// every device has an ECDH P-256 key pair, data keys are wrapped for each device by its public
// key, and the player's identity key (ECDSA P-256) signs the devices. The bytes here must match
// the Go side exactly: the hub checks the signatures and the station opens what the browser seals.

type Bytes = Uint8Array<ArrayBuffer>

const encoder = new TextEncoder()

export const toBase64 = (bytes: Uint8Array): string => btoa(String.fromCharCode(...bytes))
export const fromBase64 = (text: string): Bytes => Uint8Array.from(atob(text), (c) => c.charCodeAt(0))

function concat(...parts: Uint8Array[]): Bytes {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of parts) {
    out.set(p, at)
    at += p.length
  }
  return out
}

const text = (s: string): Bytes => encoder.encode(s)
const zero = new Uint8Array([0])

const DATA_KEY_SIZE = 32
const PUBLIC_KEY_SIZE = 65
const NONCE_SIZE = 12

const ECDH = { name: 'ECDH', namedCurve: 'P-256' } as const
const ECDSA = { name: 'ECDSA', namedCurve: 'P-256' } as const

// A device's key pair. A browser's own key is not extractable; a passkey's or the recovery
// code's is, as its private half goes to the hub sealed.
export const newDeviceKey = (extractable: boolean) =>
  crypto.subtle.generateKey(ECDH, extractable, ['deriveBits']) as Promise<CryptoKeyPair>

export const newIdentityKey = () => crypto.subtle.generateKey(ECDSA, true, ['sign', 'verify']) as Promise<CryptoKeyPair>

export async function rawPublicKey(key: CryptoKey): Promise<Bytes> {
  return new Uint8Array(await crypto.subtle.exportKey('raw', key))
}

const exportPrivateKey = async (key: CryptoKey): Promise<Bytes> =>
  new Uint8Array(await crypto.subtle.exportKey('pkcs8', key))

export const importDevicePrivateKey = (pkcs8: Bytes, extractable = false) =>
  crypto.subtle.importKey('pkcs8', pkcs8, ECDH, extractable, ['deriveBits'])

const importIdentityPrivateKey = (pkcs8: Bytes) => crypto.subtle.importKey('pkcs8', pkcs8, ECDSA, true, ['sign'])

async function aesKey(secret: Bytes, salt: Bytes, info: Bytes, usages: KeyUsage[]): Promise<CryptoKey> {
  const base = await crypto.subtle.importKey('raw', secret, 'HKDF', false, ['deriveKey'])
  return crypto.subtle.deriveKey(
    { name: 'HKDF', hash: 'SHA-256', salt, info },
    base,
    { name: 'AES-GCM', length: 256 },
    false,
    usages,
  )
}

// What a wrap is for: a data key or the identity key's private half, of one player.
const dataKeyInfo = (player: string) => concat(text('pixel-cloud data key v1'), zero, text(player))
const identityInfo = (player: string) => concat(text('pixel-cloud identity v1'), zero, text(player))
// The Steam sign-in's key has a label of its own: a wrap of it never opens as a data key, which the
// browser hands to any station that passes its check.
const signInKeyInfo = (player: string) => concat(text('pixel-cloud steam sign-in key v1'), zero, text(player))

// wrapFor seals secret for the device with the public key: a one-time ECDH key, HKDF-SHA256
// (salt: the one-time and the device's public keys), AES-256-GCM with info as associated data.
// Out: one-time public key | nonce | sealed secret, as trust.WrapDataKey writes it.
async function wrapFor(devicePublic: Bytes, secret: Bytes, info: Bytes): Promise<Bytes> {
  const device = await crypto.subtle.importKey('raw', devicePublic, ECDH, false, [])
  const oneTime = (await crypto.subtle.generateKey(ECDH, false, ['deriveBits'])) as CryptoKeyPair
  const shared = new Uint8Array(
    await crypto.subtle.deriveBits({ name: 'ECDH', public: device }, oneTime.privateKey, 256),
  )
  const oneTimePublic = await rawPublicKey(oneTime.publicKey)
  const key = await aesKey(shared, concat(oneTimePublic, devicePublic), info, ['encrypt'])
  const nonce = crypto.getRandomValues(new Uint8Array(NONCE_SIZE))
  const sealed = new Uint8Array(
    await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce, additionalData: info }, key, secret),
  )
  return concat(oneTimePublic, nonce, sealed)
}

async function unwrapWith(devicePrivate: CryptoKey, devicePublic: Bytes, wrapped: Bytes, info: Bytes): Promise<Bytes> {
  if (wrapped.length < PUBLIC_KEY_SIZE + NONCE_SIZE + 16) throw new Error('the wrapped key is cut off')
  const oneTimePublic = wrapped.slice(0, PUBLIC_KEY_SIZE)
  const oneTime = await crypto.subtle.importKey('raw', oneTimePublic, ECDH, false, [])
  const shared = new Uint8Array(await crypto.subtle.deriveBits({ name: 'ECDH', public: oneTime }, devicePrivate, 256))
  const key = await aesKey(shared, concat(oneTimePublic, devicePublic), info, ['decrypt'])
  const nonce = wrapped.slice(PUBLIC_KEY_SIZE, PUBLIC_KEY_SIZE + NONCE_SIZE)
  const sealed = wrapped.slice(PUBLIC_KEY_SIZE + NONCE_SIZE)
  return new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: nonce, additionalData: info }, key, sealed))
}

// The hub's recovery challenge, wrapped for the recovery device (trust.WrapRecoveryChallenge).
const recoveryChallengeInfo = (player: string) => concat(text('pixel-cloud recovery challenge v1'), zero, text(player))

export const wrapRecoveryChallenge = (devicePublic: Bytes, challenge: Bytes, player: string) =>
  wrapFor(devicePublic, challenge, recoveryChallengeInfo(player))

export const unwrapRecoveryChallenge = (
  devicePrivate: CryptoKey,
  devicePublic: Bytes,
  wrapped: Bytes,
  player: string,
) => unwrapWith(devicePrivate, devicePublic, wrapped, recoveryChallengeInfo(player))

export const newDataKey = (): Bytes => crypto.getRandomValues(new Uint8Array(DATA_KEY_SIZE))

export const wrapDataKey = (devicePublic: Bytes, dataKey: Bytes, player: string) =>
  wrapFor(devicePublic, dataKey, dataKeyInfo(player))

export const unwrapDataKey = (devicePrivate: CryptoKey, devicePublic: Bytes, wrapped: Bytes, player: string) =>
  unwrapWith(devicePrivate, devicePublic, wrapped, dataKeyInfo(player))

export const wrapSignInKey = (devicePublic: Bytes, key: Bytes, player: string) =>
  wrapFor(devicePublic, key, signInKeyInfo(player))

export const unwrapSignInKey = (devicePrivate: CryptoKey, devicePublic: Bytes, wrapped: Bytes, player: string) =>
  unwrapWith(devicePrivate, devicePublic, wrapped, signInKeyInfo(player))

// The identity key's private half wrapped for a device, so the device signs the devices the
// player adds from it.
export async function wrapIdentity(devicePublic: Bytes, identityPrivate: CryptoKey, player: string): Promise<Bytes> {
  return wrapFor(devicePublic, await exportPrivateKey(identityPrivate), identityInfo(player))
}

export async function unwrapIdentity(
  devicePrivate: CryptoKey,
  devicePublic: Bytes,
  wrapped: Bytes,
  player: string,
): Promise<CryptoKey> {
  return importIdentityPrivateKey(await unwrapWith(devicePrivate, devicePublic, wrapped, identityInfo(player)))
}

// What the identity key signs: trust.DeviceMessage and trust.RevokeMessage.
export const deviceMessage = (
  player: string,
  kind: string,
  name: string,
  session: string,
  publicKey: Bytes,
  credentialId: string,
) =>
  concat(
    text('pixel-cloud device v1'),
    zero,
    text(player),
    zero,
    text(kind),
    zero,
    text(name),
    zero,
    text(session),
    zero,
    text(credentialId),
    zero,
    publicKey,
  )

export const revokeMessage = (player: string, deviceId: string, newIdentity: Bytes) =>
  concat(text('pixel-cloud revoke v1'), zero, text(player), zero, text(deviceId), zero, newIdentity)

export const recoveryMessage = (player: string, challenge: Bytes, newPassword: string) =>
  concat(text('pixel-cloud recovery v1'), zero, text(player), zero, challenge, zero, text(newPassword))

// WebCrypto's ECDSA signature is r and s, 32 bytes each, as trust.VerifyIdentitySignature reads it.
export async function sign(identityPrivate: CryptoKey, message: Bytes): Promise<Bytes> {
  return new Uint8Array(await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, identityPrivate, message))
}

export async function verify(identityPublic: Bytes, message: Bytes, signature: Bytes): Promise<boolean> {
  try {
    const key = await crypto.subtle.importKey('raw', identityPublic, ECDSA, false, ['verify'])
    return await crypto.subtle.verify({ name: 'ECDSA', hash: 'SHA-256' }, key, signature, message)
  } catch {
    return false
  }
}

// A passkey's or the recovery code's private key is sealed under a key from the passkey's PRF
// output or from the code: HKDF-SHA256, then AES-256-GCM. Out: nonce | sealed key.
const sealInfo = (player: string) => concat(text('pixel-cloud device seal v1'), zero, text(player))

export async function sealPrivateKey(secret: Bytes, devicePrivate: CryptoKey, player: string): Promise<Bytes> {
  const info = sealInfo(player)
  const key = await aesKey(secret, new Uint8Array(), info, ['encrypt'])
  const nonce = crypto.getRandomValues(new Uint8Array(NONCE_SIZE))
  const plain = await exportPrivateKey(devicePrivate)
  const sealed = new Uint8Array(
    await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce, additionalData: info }, key, plain),
  )
  return concat(nonce, sealed)
}

export async function openPrivateKey(secret: Bytes, sealed: Bytes, player: string): Promise<CryptoKey> {
  const info = sealInfo(player)
  const key = await aesKey(secret, new Uint8Array(), info, ['decrypt'])
  const plain = await crypto.subtle.decrypt(
    { name: 'AES-GCM', iv: sealed.slice(0, NONCE_SIZE), additionalData: info },
    key,
    sealed.slice(NONCE_SIZE),
  )
  return importDevicePrivateKey(new Uint8Array(plain))
}

// The player's login password seals a device's private key too: logging
// in opens the saves on any device. PBKDF2-SHA256 makes a 32-byte secret of the password and a
// random salt, slow enough that a copy of the sealed key in a stolen hub is costly to guess at;
// the secret then seals as a passkey's does. Out: salt | nonce | sealed key.
const PASSWORD_ITERATIONS = 600_000
const SALT_SIZE = 16

async function passwordSecret(password: string, salt: Bytes): Promise<Bytes> {
  const base = await crypto.subtle.importKey('raw', text(password), 'PBKDF2', false, ['deriveBits'])
  return new Uint8Array(
    await crypto.subtle.deriveBits(
      { name: 'PBKDF2', hash: 'SHA-256', salt, iterations: PASSWORD_ITERATIONS },
      base,
      256,
    ),
  )
}

export async function sealWithPassword(password: string, devicePrivate: CryptoKey, player: string): Promise<Bytes> {
  const salt = crypto.getRandomValues(new Uint8Array(SALT_SIZE))
  return concat(salt, await sealPrivateKey(await passwordSecret(password, salt), devicePrivate, player))
}

export async function openWithPassword(password: string, sealed: Bytes, player: string): Promise<CryptoKey> {
  const salt = sealed.slice(0, SALT_SIZE)
  return openPrivateKey(await passwordSecret(password, salt), sealed.slice(SALT_SIZE), player)
}
