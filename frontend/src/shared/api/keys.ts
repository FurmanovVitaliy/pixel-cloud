import { request } from './client'

// The player's keys at the hub. grpc-gateway sends bytes as
// standard base64 and 64-bit numbers as strings.

export type DeviceKind = 'passkey' | 'browser' | 'recovery' | 'password'

export interface PlayerDevice {
  id: string
  name: string
  kind: DeviceKind
  createdAt: string
  credentialId?: string
  publicKey: string
  sealedPrivate?: string
  endorsement: string
  wrappedIdentity: string
  // sessionId is the login session a browser's key was made in: the page shows them as one.
  sessionId?: string
}

interface IdentityLink {
  identityKey: string
  revokedDevice?: string
  signature?: string
}

interface ArchiveKeys {
  copyVersion: string
  sealed?: boolean
  archiveVersion?: string
  wraps?: Record<string, string>
}

// SteamSignIn is the player's Steam sign-in, sealed by a browser.
export interface SteamSignIn {
  version: string
  sealed: string
  wraps?: Record<string, string>
}

// PendingKeys are the wraps of the running session's next upload.
interface PendingKeys {
  archiveVersion: string
  wraps?: Record<string, string>
}

export interface PlayerKeys {
  player: string
  identityKey?: string
  identityChain?: IdentityLink[]
  devices?: PlayerDevice[]
  archive?: ArchiveKeys
  steamSignIn?: SteamSignIn
  pending?: PendingKeys
}

export interface NewDevice {
  name: string
  kind: DeviceKind
  credentialId?: string
  publicKey: string
  sealedPrivate?: string
  endorsement: string
  wrappedIdentity: string
  // identityKey comes with the player's first device only.
  identityKey?: string
  // copyVersion and wrap give a sealed copy's data key for the new device.
  copyVersion?: string
  wrap?: string
  sessionId?: string
  // steamSignInVersion and steamSignInWrap give the Steam sign-in's key for the new device.
  steamSignInVersion?: string
  steamSignInWrap?: string
  // pendingVersion and pendingWrap give the running session's next upload key.
  pendingVersion?: string
  pendingWrap?: string
  // password is the login value of the player's password; a recovery device takes it.
  password?: string
}

export interface RecoveryChallenge {
  player: string
  identityKey: string
  device: PlayerDevice
  // wrappedChallenge opens only with the recovery device's key.
  wrappedChallenge: string
}

export interface Revocation {
  id: string
  signature: string
  newIdentityKey: string
  devices: Record<string, { endorsement: string; wrappedIdentity: string }>
}

export const keysApi = {
  get: () => request<PlayerKeys>('/play/keys'),
  addDevice: (device: NewDevice) => request<PlayerDevice>('/play/keys/devices', { method: 'POST', body: device }),
  removeDevice: (revocation: Revocation) =>
    request<object>('/play/keys/devices/remove', { method: 'POST', body: revocation }),
  setNext: (archiveVersion: string, wraps: Record<string, string>) =>
    request<object>('/play/keys/next', { method: 'POST', body: { archiveVersion, wraps } }),
  setSteamSignIn: (signIn: SteamSignIn) =>
    request<object>('/play/keys/steam-sign-in', { method: 'POST', body: signIn }),
  // The recovery file resets the password without a login: the hub gives the account's
  // recovery device and a challenge wrapped for it, and takes the opened challenge and the
  // identity key's signature of it.
  recoveryChallenge: (email: string) =>
    request<RecoveryChallenge>('/play/keys/recovery/challenge', { method: 'POST', body: { email } }),
  recover: (email: string, challenge: string, signature: string, newPassword: string) =>
    request<object>('/play/keys/recovery/reset', {
      method: 'POST',
      body: { email, challenge, signature, newPassword },
    }),
}
