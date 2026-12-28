import { ApiError } from '@/shared/api/client'
import { gamesApi } from '@/shared/api/games'
import { StartError } from '../session/session'
import { ask, BusyKept, type BusyQuestion } from './questions'

// bindError turns a failed POST /play into words for the player, with a heading of its own where
// the failure has one.
export function bindError(err: unknown): Error {
  if (err instanceof ApiError) {
    // The steam mode's refusals, told apart by the hub's codes.
    if (err.serviceCode === 'API-021')
      return new StartError('Steam is not linked', 'Link your Steam account on the account page to play.')
    if (err.serviceCode === 'API-022')
      return new StartError(
        'Your Steam games are hidden',
        'Your Steam profile hides your games. Set “Game details” to Public on Steam, then try again.',
      )
    if (err.serviceCode === 'API-023')
      return new StartError('Not in your Steam library', 'Your Steam account does not own this game.')
    // The home PC is still downloading its Steam client: the next try may work.
    if (err.serviceCode === 'API-024')
      return new StartError('Steam is getting ready', 'The server is getting Steam ready. Try again in a few minutes.')
    if (err.status === 401) return new StartError('Your login has expired', 'Log in again to play.')
    if (err.status === 403) return new StartError('Not allowed to play', 'This account cannot play right now.')
    if (err.status === 404) return new StartError('This game is gone', 'This game is no longer in the library.')
    // One session per player: the other game ends 5 minutes after its page is left.
    if (err.serviceCode === 'API-018')
      return new StartError(
        'Still in another game',
        'You are still in another game. Leave it, or wait 5 minutes for it to end.',
      )
    if (err.serviceCode === 'DEMO-001' || err.serviceCode === 'DEMO-005')
      return new StartError('Demo unavailable', 'The demo is unavailable right now. Try again in a few minutes.')
    if (err.serviceCode === 'DEMO-004')
      return new StartError('Too many demo sessions', 'Too many demo sessions from your network. Wait a minute.')
    if (err.serviceCode === 'DEMO-002')
      return new StartError(
        'The demo is busy',
        'Someone is playing the demo right now. Demo sessions last up to 5 minutes — try again shortly.',
      )
    // 503: every PC with the game is off or busy.
    if (err.status === 503)
      return new StartError(
        'Every server is busy',
        'Every server with this game is busy or offline. Try again in a few minutes.',
      )
  }
  return new Error('The game could not be started. Try again in a moment.')
}

// One POST /play per game at a time: a page that mounts twice (React's StrictMode, a quick
// leave and return) would otherwise bind two sessions, and the station refuses the second
// while the first holds the slot.
const binding = new Map<string, Promise<string>>()

const isBusy = (err: unknown) => err instanceof ApiError && err.serviceCode === 'API-018'

// bindOrEnd binds the game; a player still in another game is asked whether to end it, and on yes
// it is ended and the game bound again. The other game's saves reach the server before
// this one opens them (entities/keys sessionKeys — awaitLastCopy).
export async function bindOrEnd(bind: () => Promise<string>, show: (q: BusyQuestion | null) => void): Promise<string> {
  try {
    return await bind()
  } catch (err) {
    if (!isBusy(err)) throw err
  }
  const current = await gamesApi.current().catch(() => null)
  // It ended meanwhile.
  if (!current) return bind()
  const name = await gamesApi
    .get(current.gameId)
    .then((a) => a.game.name)
    .catch(() => '')
  if (!(await ask<BusyQuestion>(show, { current: { gameId: current.gameId, name } }))) throw new BusyKept(name)
  await endGame(current.gameId)
  return bind()
}

// endGame ends the player's own game on the station, its progress saved first. The answer may not come
// back (the connection dropped while the station stopped the game): it has ended once the server no
// longer has it.
export async function endGame(gameId: string): Promise<void> {
  await gamesApi.endPlay(gameId).catch((err: unknown) => untilEnded(gameId, err))
}

// How long and how often the page looks whether the other game has ended; a station stops a game
// and sends its saves in some ten seconds.
const ENDED_WAIT_MS = 30_000
const ENDED_LOOK_MS = 1_000

// untilEnded waits until the player's game is no longer gameId; still there after ENDED_WAIT_MS,
// the error of its end is thrown.
async function untilEnded(gameId: string, err: unknown): Promise<void> {
  for (let waited = 0; waited < ENDED_WAIT_MS; waited += ENDED_LOOK_MS) {
    const current = await gamesApi.current().catch(() => undefined)
    if (current === null || (current && current.gameId !== gameId)) return
    await new Promise((resolve) => setTimeout(resolve, ENDED_LOOK_MS))
  }
  throw err
}

export function bindOnce(gameId: string, bind: () => Promise<string>): Promise<string> {
  let pending = binding.get(gameId)
  if (!pending) {
    pending = bind().finally(() => binding.delete(gameId))
    binding.set(gameId, pending)
  }
  return pending
}
