import type { EndReason, usePlaySession } from '@/features/play'

type Session = ReturnType<typeof usePlaySession>

// What keeps the session from starting: the player's saved games are not open in this tab.
export interface Gate {
  status: 'loading' | 'locked' | 'none' | 'changed' | 'error'
  error?: string
}

// The game being closed from the menu: asked — the server closes it, stuck — it did not answer, done.
export type Ending = 'asked' | 'stuck' | 'done' | null

export interface SessionFacts extends Pick<Session, 'state' | 'start' | 'busy' | 'untrusted' | 'older' | 'saving'> {
  gate: Gate | null
  tapToPlay: boolean
  demo: boolean
  // The session opens the player's saved games: not in a demo, nor when they chose to play without.
  saves: boolean
  // The game has been on the screen in this session.
  ran: boolean
  ending: Ending
  // The player answered a question of the start with a no.
  declined: boolean
}

// One screen around the game: what it is about, what happens and what can be done (kind).
export interface SessionView {
  kind: 'steps' | 'locked' | 'closed' | 'busy' | 'untrusted' | 'older' | 'tap' | 'lost' | 'ending' | 'stuck' | 'ended'
  label: string
  title: string
  text: string
  // The step of the start that runs now.
  step?: Step
}

export type Step = 'Saved games' | 'Server' | 'Stream' | 'Game'

export const stepsOf = (saves: boolean): Step[] => [
  ...(saves ? (['Saved games'] as const) : []),
  'Server',
  'Stream',
  'Game',
]

const ENDED: Record<EndReason, { title: string; text: string }> = {
  restart: {
    title: 'The game is closed',
    text: 'It was closed, the server dropped it, or you were away longer than 5 minutes.',
  },
  login: { title: 'Your login has expired', text: 'Log in again to come back to the game.' },
  blocked: { title: 'This account is blocked', text: 'Ask the owner of PixelCloud.' },
  error: { title: 'Something went wrong', text: '' },
}

const starting = (step: Step, title: string, text: string): SessionView => ({
  kind: 'steps',
  label: 'Starting',
  step,
  title,
  text,
})

// The keys wait for the copy of the game that just ended to reach the hub.
const saving = (step: Step) =>
  starting(step, 'Saving your last game', 'It has just ended; its saves reach the server in a moment.')

const OPENING = 'Opening your saved games'

function gated({ status, error }: Gate): SessionView {
  switch (status) {
    case 'loading':
      return starting('Saved games', OPENING, 'They open with your login, in this browser.')
    case 'locked':
      return {
        kind: 'locked',
        label: 'Saved games',
        title: 'Your saves are locked',
        text: 'This browser keeps no key to them yet. Your password opens them here.',
      }
    case 'none':
      return {
        kind: 'closed',
        label: 'Saved games',
        title: 'Your saved games are not set up',
        text: 'Log out and log in again with your password: that sets them up. Then come back to play.',
      }
    default:
      return { kind: 'closed', label: 'Saved games', title: 'Your saved games did not open', text: error ?? '' }
  }
}

function ended({ state, ending, saves, demo, ran, declined }: SessionFacts): SessionView {
  const label = 'Session ended'
  if (ending === 'done')
    return {
      kind: 'ended',
      label,
      title: ENDED.restart.title,
      text: saves ? 'Its saves are on the server.' : 'You played without your saves: nothing of it was kept.',
    }
  if (state.phase !== 'ended') return { kind: 'ended', label, ...ENDED.restart }
  const told = ENDED[state.reason]
  if (state.reason === 'error')
    return {
      kind: 'ended',
      label: ran ? label : 'Not started',
      title: state.title || (declined ? 'The game was not started' : told.title),
      text: state.message ?? '',
    }
  if (demo && state.reason === 'restart')
    return {
      kind: 'ended',
      label,
      title: 'The demo is over',
      text: 'Its 5 minutes have passed, or the game was closed.',
    }
  return { kind: 'ended', label, title: state.title || told.title, text: told.text }
}

// sessionView is the screen around the game now; null while the game itself is on it.
export function sessionView(facts: SessionFacts): SessionView | null {
  const { gate, state, start, busy, untrusted, older, ran, ending, saves } = facts
  if (gate) return gated(gate)
  if (ending === 'asked')
    return {
      kind: 'ending',
      label: 'Ending',
      title: saves ? 'Saving your progress' : 'Closing the game',
      text: 'The server closes the game. This can take ten seconds.',
    }
  if (ending === 'stuck')
    return {
      kind: 'stuck',
      label: 'Ending',
      title: 'The server did not answer',
      text: 'The game may still run. Left as it is, it closes by itself in 5 minutes.',
    }
  if (busy)
    return {
      kind: 'busy',
      label: 'One game at a time',
      title: busy.current.name ? `You are still playing ${busy.current.name}` : 'You are still in another game',
      text: 'End it to start this one: its progress is saved first. A game left without ending waits 5 minutes for you.',
    }
  if (ending === 'done' || state.phase === 'ended') return ended(facts)
  if (state.phase === 'streaming') {
    if (untrusted)
      return {
        kind: 'untrusted',
        label: 'Steam sign-in',
        title: 'Steam does not remember you on this server',
        text: 'The owner has not marked it as trusted. Sign in with the QR code Steam shows in the game: it signs out when the session ends.',
      }
    if (older)
      return {
        kind: 'older',
        label: 'Saved games',
        title: 'These saves are older than your last ones',
        text:
          (older.copy.offered === 0
            ? 'The server offers saves from before they were locked with your password. '
            : 'The server offers an older copy than your last game on this device made. ') +
          'If you play with it, newer progress does not come back.',
      }
    if (start === 'running')
      return facts.tapToPlay
        ? {
            kind: 'tap',
            label: 'Ready',
            title: 'The game is ready',
            text: 'This browser starts the picture and sound after a tap.',
          }
        : null
  }
  // The game that ran waits paused: whatever the connection does till then is one wait for the player.
  if (ran)
    return {
      kind: 'lost',
      label: 'Connection lost',
      title: 'Reconnecting',
      text: 'The game is paused and waits for you.',
    }
  if (state.phase === 'streaming') {
    if (facts.saving) return saving('Game')
    return start === 'starting' || !saves
      ? starting('Game', 'Starting the game', 'The first picture comes in a moment.')
      : starting('Game', OPENING, 'The server puts your progress in place.')
  }
  if (state.phase === 'binding')
    return facts.saving
      ? saving('Server')
      : starting('Server', 'Finding a server', 'One that has the game and is free.')
  return starting(
    'Stream',
    'Connecting to the stream',
    state.phase === 'reconnecting'
      ? `It did not get through: attempt ${state.attempt + 1}.`
      : 'Looking for the shortest way to the server.',
  )
}
