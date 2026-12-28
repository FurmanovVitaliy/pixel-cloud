import { fromBase64, newDataKey, toBase64, unwrapDataKey, wrapDataKey } from '../lib/crypto'
import type { KeyState, Unlocked } from './manager'
import { openSignIn, type SignInFiles } from './steamSignIn'

// The keys of the player's data for one session. The station gets the data key of the
// player's copy in the hub, to open it, and a new one for the session's uploads, which the hub keeps
// wrapped for every device the player's identity key signed. The station never sees a device's key.

// StartKeys is what the station's keys channel takes; station-node — keysMessage reads it.
interface StartKeys {
  old_key: string
  old_version: number
  new_key: string
  new_version: number
  // trusted: the owner trusts the station with the player's Steam sign-in, which comes along
  // when the hub has one this device opens; any other station signs Steam out at the
  // session's end.
  trusted: boolean
  steam_sign_in?: SignInFiles
}

// OlderCopy is a copy of the player's older than the one this browser last saw in the hub: the owner
// restored an older one, or the hub rolls the player's data back. 0 is a plain copy or none at all.
export interface OlderCopy {
  seen: number
  offered: number
}

export class OlderCopyRefused extends Error {
  constructor() {
    super('You chose not to play with the older copy of your saved games.')
    this.name = 'OlderCopyRefused'
  }
}

// ArchiveMemory is the archive version the player's last game from this browser was sealed as:
// remembered once the station runs the game, whose final upload then carries it, so the hub
// offering anything older — even by one version — is asked about. Only this browser knows it: a new
// device takes any copy.
export interface ArchiveMemory {
  seen(player: string): number
  see(player: string, version: number): void
}

const MEMORY_KEY = 'pixelcloud.archive.'

export const archiveMemory: ArchiveMemory = {
  seen(player) {
    try {
      return Number(localStorage.getItem(MEMORY_KEY + player)) || 0
    } catch {
      return 0
    }
  },
  see(player, version) {
    try {
      localStorage.setItem(MEMORY_KEY + player, String(version))
    } catch {
      // A browser that keeps nothing only asks nothing of an older copy.
    }
  },
}

// MAX_SIGN_IN keeps the keys message within what the station takes (station-node — maxKeysMessage).
const MAX_SIGN_IN = 56 * 1024

export interface SessionKeyDeps {
  // state is the player's keys as the hub has them now, checked.
  state: KeyState
  unlocked: Unlocked
  setNext: (archiveVersion: string, wraps: Record<string, string>) => Promise<unknown>
  memory: ArchiveMemory
  // confirmOlder asks the player whether to play with an older copy.
  confirmOlder: (copy: OlderCopy) => Promise<boolean>
  // trusted: the station's certificate says the owner trusts it with the Steam sign-in.
  trusted: boolean
  // reload reads the player's keys again: a game just ended uploads its last copy some seconds
  // after, and a game started before then saw an older copy. Without it nothing is waited.
  reload?: () => Promise<KeyState>
  // onWait tells the page the copy of the last game is awaited.
  onWait?: () => void
  // waitMs and everyMs: how long the copy is awaited, and how often the keys are read again.
  waitMs?: number
  everyMs?: number
}

// A station sends the last copy within seconds of the game's end (about 3 s, 7 s when the session
// ran out). A copy not there after LAST_COPY_WAIT_MS is not on its way: the station lost it, and
// the player is asked rather than kept waiting.
export const LAST_COPY_WAIT_MS = 20_000
export const LAST_COPY_EVERY_MS = 2_000

const offeredOf = (state: KeyState) => (state.keys.archive?.sealed ? Number(state.keys.archive.archiveVersion ?? 0) : 0)

// awaitLastCopy reads the keys again while the hub offers an older copy than the last game from
// this browser, for up to waitMs: that game's last upload is on its way.
async function awaitLastCopy(deps: SessionKeyDeps, state: KeyState, seen: number): Promise<KeyState> {
  if (!deps.reload || offeredOf(state) >= seen) return state
  deps.onWait?.()
  const until = Date.now() + (deps.waitMs ?? LAST_COPY_WAIT_MS)
  while (offeredOf(state) < seen && Date.now() < until) {
    await new Promise((done) => setTimeout(done, deps.everyMs ?? LAST_COPY_EVERY_MS))
    state = await deps.reload()
  }
  return state
}

// SessionKeys are the station's keys and what to remember once the station runs the game.
export interface SessionKeys {
  message: StartKeys
  onRunning: () => void
}

// sessionKeys opens the data key of the player's copy with this device, makes the session's new one
// and gives the hub its wraps; a copy older than the last game's plays only if the player says so.
export async function sessionKeys(deps: SessionKeyDeps): Promise<SessionKeys> {
  const { unlocked } = deps
  const seen = deps.memory.seen(deps.state.player)
  const state = await awaitLastCopy(deps, deps.state, seen)
  const archive = state.keys.archive
  const offered = offeredOf(state)
  if (offered < seen && !(await deps.confirmOlder({ seen, offered }))) throw new OlderCopyRefused()

  let oldKey = ''
  if (offered > 0) {
    const mine = archive?.wraps?.[unlocked.device.id]
    if (!mine) throw new Error('This device cannot open your saved games.')
    const key = await unwrapDataKey(
      unlocked.devicePrivate,
      fromBase64(unlocked.device.publicKey),
      fromBase64(mine),
      state.player,
    )
    oldKey = toBase64(key)
  }

  // Newer than any copy the hub has or this browser saw: the hub takes no older one.
  const next = Math.max(seen, offered) + 1
  const dataKey = newDataKey()
  const wraps: Record<string, string> = {}
  for (const d of state.devices)
    wraps[d.id] = toBase64(await wrapDataKey(fromBase64(d.publicKey), dataKey, state.player))
  await deps.setNext(String(next), wraps)

  // A sign-in this device cannot open, or too large for the station's channel, is none: Steam asks
  // for the QR, and the new one is sealed.
  const opened = deps.trusted
    ? await openSignIn(state.keys.steamSignIn, unlocked, state.player).catch(() => undefined)
    : undefined
  const signIn = opened && JSON.stringify(opened).length <= MAX_SIGN_IN ? opened : undefined

  return {
    message: {
      old_key: oldKey,
      old_version: offered,
      new_key: toBase64(dataKey),
      new_version: next,
      trusted: deps.trusted,
      ...(signIn && { steam_sign_in: signIn }),
    },
    onRunning: () => deps.memory.see(state.player, next),
  }
}
