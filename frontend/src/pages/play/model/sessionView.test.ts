import { expect, it } from 'vitest'
import { sessionView, stepsOf, type SessionFacts } from './sessionView'

const facts: SessionFacts = {
  gate: null,
  state: { phase: 'binding' },
  start: null,
  busy: null,
  untrusted: null,
  older: null,
  saving: false,
  tapToPlay: false,
  demo: false,
  saves: true,
  ran: false,
  ending: null,
  declined: false,
}
const view = (now: Partial<SessionFacts>) => sessionView({ ...facts, ...now })

it('goes through the steps of a start', () => {
  expect(stepsOf(true)).toEqual(['Saved games', 'Server', 'Stream', 'Game'])
  expect(stepsOf(false)).toEqual(['Server', 'Stream', 'Game'])
  expect(view({ gate: { status: 'loading' } })).toMatchObject({ kind: 'steps', step: 'Saved games' })
  expect(view({})).toMatchObject({ kind: 'steps', step: 'Server' })
  expect(view({ state: { phase: 'connecting' } })).toMatchObject({ kind: 'steps', step: 'Stream' })
  expect(view({ state: { phase: 'streaming' }, start: 'waiting' })).toMatchObject({
    step: 'Game',
    title: 'Opening your saved games',
  })
  expect(view({ state: { phase: 'streaming' }, start: 'starting' })).toMatchObject({
    step: 'Game',
    title: 'Starting the game',
  })
  expect(view({ state: { phase: 'streaming' }, start: 'running' })).toBeNull()
})

it('has no saved games to open without them', () => {
  expect(view({ state: { phase: 'streaming' }, start: 'waiting', saves: false })?.title).toBe('Starting the game')
})

it('asks for a tap only once the game runs', () => {
  expect(view({ state: { phase: 'streaming' }, start: 'starting', tapToPlay: true })?.kind).toBe('steps')
  expect(view({ state: { phase: 'streaming' }, start: 'running', tapToPlay: true })?.kind).toBe('tap')
})

// The connection goes through several phases on its way back: the player waits once.
it('shows one wait for a game whose connection was lost', () => {
  for (const state of [
    { phase: 'reconnecting', attempt: 1 },
    { phase: 'connecting' },
    { phase: 'streaming' },
  ] as SessionFacts['state'][])
    expect(view({ state, start: 'starting', ran: true })?.kind).toBe('lost')
})

it('says which attempt a start that did not get through is on', () => {
  expect(view({ state: { phase: 'reconnecting', attempt: 1 } })).toMatchObject({
    kind: 'steps',
    text: 'It did not get through: attempt 2.',
  })
})

it('follows a game ended from the menu', () => {
  const ran = { ran: true, state: { phase: 'streaming' }, start: 'running' } as const
  expect(view({ ...ran, ending: 'asked' })).toMatchObject({ kind: 'ending', title: 'Saving your progress' })
  expect(view({ ...ran, ending: 'asked', saves: false })?.title).toBe('Closing the game')
  expect(view({ ...ran, ending: 'stuck' })?.kind).toBe('stuck')
  expect(view({ ...ran, ending: 'done' })).toMatchObject({ kind: 'ended', text: 'Its saves are on the server.' })
})

it('tells the ends apart', () => {
  const end = (reason: string, more: Partial<SessionFacts> = {}) =>
    view({ state: { phase: 'ended', reason } as SessionFacts['state'], ...more })
  expect(end('restart', { ran: true })?.title).toBe('The game is closed')
  expect(end('restart', { demo: true })?.title).toBe('The demo is over')
  expect(end('login')?.title).toBe('Your login has expired')
  expect(end('error')).toMatchObject({ label: 'Not started', title: 'Something went wrong' })
  expect(end('error', { declined: true })?.title).toBe('The game was not started')
  expect(end('error', { ran: true })?.label).toBe('Session ended')
})
