import { useEffect, useSyncExternalStore } from 'react'
import { keysApi } from '@/shared/api/keys'
import { thisDevice } from '@/shared/lib/thisDevice'
import { browserKeys, browserPasskeys } from './browser'
import { authApi } from '@/shared/api/auth'
import { loginValue, newRecoveryCode } from '../lib/password'
import { archiveMemory, sessionKeys, type OlderCopy, type SessionKeys } from './sessionKeys'
import { keepSignIn, type SignInFiles } from './steamSignIn'
import { onTvApp } from '@/shared/lib/tvApp'
import {
  addPassword,
  addRecovery,
  addRemoteBrowser,
  addThisBrowser,
  dropDeadBrowsers,
  rebindBrowser,
  KeysChangedError,
  loadKeys,
  openIdentity,
  revoke,
  replacePassword,
  resealAfterReset,
  setUpWithPassword,
  unlockHere,
  unlockWithPassword,
  unlockWithRecoveryCode,
  type KeyDeps,
  type KeyState,
  type Unlocked,
} from './manager'

// The player's keys of this tab, out of the player's sight: logging in with the
// password makes them the first time and opens them on any device, this browser keeps a key of its
// own so a reload asks nothing, and removing a device from the page takes its key too. The opened
// keys live in this tab's memory only and outlive its page changes, so the play page finds them.

// none: the player has no keys yet, the next login makes them; locked: this browser keeps no key,
// the password opens them.
type KeysStatus = 'loading' | 'none' | 'open' | 'locked' | 'changed' | 'error'

export interface KeysView {
  status: KeysStatus
  state?: KeyState
  unlocked?: Unlocked
  busy: boolean
  error?: string
  // withoutSaves: the player chose to play with the keys locked; the station plays a clean profile
  // and the saves the hub keeps stay as they are. This tab only.
  withoutSaves?: boolean
}

const deps: KeyDeps = { api: keysApi, local: browserKeys, passkeys: browserPasskeys }

let view: KeysView = { status: 'loading', busy: false }
// account is the login the keys are read for; another one starts over. generation counts the
// logins of the tab: what a call for an earlier one brings back is dropped.
let account = ''
let generation = 0
const listeners = new Set<() => void>()

function set(next: Partial<KeysView>) {
  view = { ...view, ...next }
  for (const l of listeners) l()
}

// setFor writes only while the login the call began with is still the one.
function setFor(gen: number, next: Partial<KeysView>) {
  if (gen === generation) set(next)
}

const message = (err: unknown) => (err instanceof Error ? err.message : String(err))

function deviceName(): string {
  const ua = navigator.userAgent
  if (onTvApp()) return 'PixelCloud TV app'
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /Firefox\//.test(ua)
      ? 'Firefox'
      : /Chrome\//.test(ua)
        ? 'Chrome'
        : /Safari\//.test(ua)
          ? 'Safari'
          : 'Browser'
  const os = /Android/.test(ua)
    ? 'Android'
    : /iPhone|iPad/.test(ua)
      ? 'iOS'
      : /Mac OS/.test(ua)
        ? 'macOS'
        : /Windows/.test(ua)
          ? 'Windows'
          : /Linux/.test(ua)
            ? 'Linux'
            : ''
  return os ? `${browser} on ${os}` : browser
}

async function refresh(): Promise<void> {
  const gen = generation
  try {
    const state = await loadKeys(deps, account)
    if (!state.identity) {
      setFor(gen, { status: 'none', state, unlocked: undefined })
      return
    }
    // A device opened before stays open while the player still has it.
    const kept = view.unlocked && state.devices.find((d) => d.id === view.unlocked!.device.id)
    const unlocked = kept ? await unlockAgain(state, kept) : await unlockHere(deps, state)
    setFor(gen, { status: unlocked ? 'open' : 'locked', state, unlocked: unlocked ?? undefined })
  } catch (err) {
    setFor(gen, { status: err instanceof KeysChangedError ? 'changed' : 'error', error: message(err) })
  }
}

// withPassword makes or opens the keys with the login password, and this browser keeps a key of
// its own from then on; an account whose keys the password does not open yet gets a key it seals.
async function withPassword(gen: number, password: string): Promise<void> {
  let state = await loadKeys(deps, account)
  if (!state.identity) {
    await setUpWithPassword(deps, state, password, deviceName(), thisDevice.get() ?? '')
    return
  }
  const here = await unlockHere(deps, state)
  const byPassword = await unlockWithPassword(state, password)
  let unlocked = here ?? byPassword
  if (!unlocked || gen !== generation) return
  setFor(gen, { unlocked, withoutSaves: false })
  unlocked = await withoutDeadBrowsers(gen, unlocked)
  if (here) unlocked = await toThisLogin(gen, unlocked)
  state = await loadKeys(deps, account)
  if (!here) {
    await addThisBrowser(deps, state, unlocked, deviceName(), thisDevice.get() ?? '')
    state = await loadKeys(deps, account)
  }
  if (!state.devices.some((d) => d.kind === 'password')) await addPassword(deps, state, unlocked, password)
  // The password was reset elsewhere, by email: this browser holds a key, so it seals one with the
  // new password, and the saves open with it on every device again.
  else if (!byPassword) await replacePassword(deps, account, unlocked, password)
}

// withoutDeadBrowsers revokes the keys of the player's browsers whose login has ended. A
// failure leaves them: the login goes on, the next one tries again.
async function withoutDeadBrowsers(gen: number, unlocked: Unlocked): Promise<Unlocked> {
  try {
    const sessions = await authApi.sessions()
    const alive = new Set(sessions.filter((s) => s.status === 'SESSION_ACTIVE').map((s) => s.sessionId))
    const reopened = await dropDeadBrowsers(deps, account, unlocked, (session) => alive.has(session))
    if (reopened !== unlocked) setFor(gen, { unlocked: reopened })
    return reopened
  } catch {
    return unlocked
  }
}

// toThisLogin ties this browser's own key to the login it has just made, when the key came in an
// earlier one. A failure leaves the key as it is: the next login tries again.
async function toThisLogin(gen: number, unlocked: Unlocked): Promise<Unlocked> {
  const session = thisDevice.get() ?? ''
  if (!session || unlocked.device.kind !== 'browser' || unlocked.device.sessionId === session) return unlocked
  try {
    const rebound = await rebindBrowser(deps, account, unlocked, deviceName(), session)
    setFor(gen, { unlocked: rebound })
    return rebound
  } catch {
    return unlocked
  }
}

// unlockAgain opens the device's identity key anew: a revocation wraps a new one for it.
async function unlockAgain(state: KeyState, device: KeyState['devices'][number]): Promise<Unlocked | null> {
  try {
    return {
      ...view.unlocked!,
      device,
      identityPrivate: await openIdentity(state, device, view.unlocked!.devicePrivate),
    }
  } catch {
    return null
  }
}

// act runs one change of the keys at a time, then reads them again.
async function act(run: (gen: number) => Promise<void>): Promise<boolean> {
  if (view.busy) return false
  const gen = generation
  set({ busy: true, error: undefined })
  try {
    await run(gen)
    if (gen === generation) await refresh()
    return true
  } catch (err) {
    setFor(gen, { error: message(err) })
    return false
  } finally {
    setFor(gen, { busy: false })
  }
}

export const keysActions = {
  refresh,
  // openWithPassword opens the keys where this browser keeps none, with the login password.
  openWithPassword: (password: string) =>
    act(async (gen) => {
      await withPassword(gen, password)
      if (gen === generation && !view.unlocked)
        throw new Error(
          'The password does not open your saves: it was reset since they were last opened. Log in with it on a device where your saves are open, then try again here, or use your recovery file.',
        )
    }),
  // forget takes out every key of the browser logged in as session: the page ends the session
  // itself. It needs the keys open here.
  forget: (session: string) =>
    act(async (gen) => {
      for (;;) {
        const device = view.state?.devices.find((d) => d.kind === 'browser' && d.sessionId === session)
        if (!device || gen !== generation) return
        await removeOne(gen, device.id)
      }
    }),
  // remove takes out one device that opens the player's saves.
  remove: (deviceId: string) => act((gen) => removeOne(gen, deviceId)),
  // openWithRecovery opens the keys with the recovery file's code where the password does not:
  // this browser keeps a key, and the password seals one in place of the old one's.
  openWithRecovery: (code: string, password: string) =>
    act(async (gen) => {
      const state = await loadKeys(deps, account)
      const unlocked = await unlockWithRecoveryCode(state, code)
      if (gen !== generation) return
      setFor(gen, { unlocked, withoutSaves: false })
      await addThisBrowser(deps, state, unlocked, deviceName(), thisDevice.get() ?? '')
      await replacePassword(deps, account, unlocked, password)
    }),
  // playWithoutSaves lets the games start with the keys locked, in this tab.
  playWithoutSaves: () => set({ withoutSaves: true }),
}

// removeOne revokes the device and reads the keys again: the revocation hands over to a new
// identity key, which the next revocation signs with.
async function removeOne(gen: number, deviceId: string): Promise<void> {
  if (!view.unlocked) throw new Error('Open your saves on this device first.')
  await revoke(deps, view.state!, view.unlocked, deviceId)
  if (view.unlocked.device.id === deviceId) setFor(gen, { unlocked: undefined })
  await refresh()
}

// usePlayerKeys gives the keys of the player logged in as forAccount (their email), read once per
// login in this tab.
export function usePlayerKeys(forAccount: string): KeysView {
  const current = useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => view,
  )
  useEffect(() => {
    if (forAccount && forAccount !== account) {
      forgetKeys()
      account = forAccount
      void refresh()
    }
  }, [forAccount])
  return current
}

// startKeys gives the station the keys of the player's data for a session, from the player's keys as
// the hub has them now, and the Steam sign-in to a trusted one; they must be open
// in this tab. A player who chose to play without saves gets a clean profile: nothing is opened,
// sealed or uploaded, and the copies in the hub stay.
export async function startKeys(
  confirmOlder: (copy: OlderCopy) => Promise<boolean>,
  trusted: boolean,
  onWait?: () => void,
): Promise<SessionKeys | { message: { clean: true }; onRunning: () => void }> {
  const unlocked = view.unlocked
  if (!unlocked && view.withoutSaves) return { message: { clean: true }, onRunning: () => {} }
  if (!unlocked) throw new Error('Your saved games are not open on this device.')
  const state = await loadKeys(deps, account)
  return sessionKeys({
    state,
    unlocked,
    setNext: keysApi.setNext,
    memory: archiveMemory,
    confirmOlder,
    trusted,
    reload: () => loadKeys(deps, account),
    onWait,
  })
}

// keepSteamSignIn keeps in the hub the Steam sign-in a trusted station sent, sealed for
// the player's devices the identity key signed.
export async function keepSteamSignIn(files: SignInFiles): Promise<void> {
  await keepSignIn(files, await loadKeys(deps, account), keysApi.setSteamSignIn)
}

// forgetKeys drops what this tab knows of the keys, on logout: another player may log in here.
export function forgetKeys(): void {
  generation++
  account = ''
  set({ status: 'loading', state: undefined, unlocked: undefined, busy: false, error: undefined, withoutSaves: false })
}

// The TV app's device, the name auth gives that session.
const TV_DEVICE = 'PixelCloud TV app'

// confirmTv signs the TV in from this phone. The password, when the saves are not already open
// here, stays on the phone: it opens the keys, and the TV receives only a key wrapped for it.
// withSaves false is the same choice as playing without saves.
export async function confirmTv(code: string, password: string, withSaves: boolean): Promise<void> {
  const normalized = code.replace(/[-\s]/g, '').toUpperCase()
  if (withSaves && !view.unlocked) {
    if (!password) throw new Error('Enter your password.')
    const gen = generation
    await withPassword(gen, password)
    if (gen === generation) await refresh()
    if (!view.unlocked) {
      throw new Error(
        'The password does not open your saves: it was reset since they were last opened. Log in with it on a device where your saves are open, then try again here, or use your recovery file.',
      )
    }
  }
  const claim = await authApi.claimTv(normalized)
  if (!withSaves) {
    await authApi.finishTv(normalized, '')
    return
  }
  const state = view.state ?? (await loadKeys(deps, account))
  const unlocked = view.unlocked
  if (!unlocked) throw new Error('Open your saves on this device first.')
  const id = await addRemoteBrowser(deps, state, unlocked, TV_DEVICE, claim.sessionId, claim.publicKey)
  await authApi.finishTv(normalized, id)
}

// keysAtLogin makes or opens the player's keys with the password they have just logged in with,
// out of their sight; a failure here only leaves the keys for the next login.
export function keysAtLogin(forAccount: string, password: string): Promise<void> {
  forgetKeys()
  account = forAccount
  const gen = generation
  return withPassword(gen, password)
    .catch((err: unknown) => setFor(gen, { error: message(err) }))
    .then(() => (gen === generation ? refresh() : undefined))
}

// makeRecovery makes the player's recovery file key: the keys get a device it seals, which also
// resets the password, so the hub asks for the password. It gives the key for the file.
export async function makeRecovery(email: string, password: string): Promise<string> {
  if (!view.state || !view.unlocked) throw new Error('Your saves are not open on this device.')
  const code = newRecoveryCode()
  await addRecovery(deps, view.state, view.unlocked, code, await loginValue(email, password))
  await refresh()
  return code
}

// changePassword changes the login password and the key to the saves it seals, together.
export async function changePassword(email: string, oldPassword: string, newPassword: string): Promise<void> {
  if (!view.unlocked) throw new Error('Your saves are not open on this device.')
  await authApi.changePassword(await loginValue(email, oldPassword), await loginValue(email, newPassword))
  await replacePassword(deps, account, view.unlocked, newPassword)
  set({ unlocked: undefined })
  await refresh()
}

// keysAfterReset opens the saves with the recovery file's key after a password reset: this
// browser keeps a key, and the new password seals one in place of the lost one's.
export async function keysAfterReset(forAccount: string, code: string, newPassword: string): Promise<void> {
  forgetKeys()
  account = forAccount
  const state = await loadKeys(deps, account)
  const unlocked = await unlockWithRecoveryCode(state, code)
  await addThisBrowser(deps, state, unlocked, deviceName(), thisDevice.get() ?? '')
  await replacePassword(deps, account, unlocked, newPassword)
  await refresh()
}

// keysAfterEmailReset moves the saves to a password reset by email. True when this
// browser holds a key and sealed one with the new password; false leaves the saves locked here,
// for the recovery file.
export async function keysAfterEmailReset(forAccount: string, newPassword: string): Promise<boolean> {
  forgetKeys()
  account = forAccount
  const moved = await resealAfterReset(deps, account, newPassword)
  await refresh()
  if (moved && view.unlocked) await toThisLogin(generation, view.unlocked)
  return moved
}
