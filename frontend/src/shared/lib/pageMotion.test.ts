import { expect, it, vi } from 'vitest'
import {
  MOTION_MOST_MS,
  RAPID_MS,
  afterPageMotion,
  classifyNav,
  motionFor,
  startPageMotion,
  type NavPath,
} from './pageMotion'

const at = (pathname: string, hash = ''): NavPath => ({ pathname, search: '', hash })

it('keeps a search or a hash on the same page still', () => {
  expect(
    classifyNav({ pathname: '/library', search: '', hash: '' }, { pathname: '/library', search: '?q=a', hash: '' }),
  ).toBe('none')
  expect(classifyNav(at('/details', '#about'), at('/details', '#legal'))).toBe('none')
})

it('pushes a game and pops back to its list', () => {
  expect(classifyNav(at('/library'), at('/game/1'))).toBe('push')
  expect(classifyNav(at('/game/1'), at('/library'))).toBe('pop')
  expect(classifyNav(at('/demo'), at('/demo/game/1'))).toBe('push')
  expect(classifyNav(at('/demo/game/1'), at('/demo'))).toBe('pop')
  expect(classifyNav(at('/game/1'), at('/'))).toBe('pop')
})

it('slides the bar in the direction of the section', () => {
  expect(classifyNav(at('/library'), at('/details'))).toBe('tab-forward')
  expect(classifyNav(at('/details'), at('/library'))).toBe('tab-back')
  expect(classifyNav(at('/details'), at('/account'))).toBe('tab-forward')
  expect(classifyNav(at('/account'), at('/'))).toBe('tab-back')
  expect(classifyNav(at('/game/1'), at('/account'))).toBe('tab-forward')
})

it('falls through the home page into the library and rises back out of it', () => {
  expect(classifyNav(at('/'), at('/library'))).toBe('dive')
  expect(classifyNav(at('/'), at('/demo'))).toBe('dive')
  expect(classifyNav(at('/library'), at('/'))).toBe('surface')
  expect(classifyNav(at('/demo'), at('/'))).toBe('surface')
})

it('changes the sign-in forms in place instead of sliding them', () => {
  expect(classifyNav(at('/'), at('/login'))).toBe('swap')
  expect(classifyNav(at('/login'), at('/'))).toBe('swap')
  expect(classifyNav(at('/login'), at('/register'))).toBe('morph')
  expect(classifyNav(at('/register'), at('/login'))).toBe('morph')
  expect(classifyNav(at('/login'), at('/forgot-password'))).toBe('morph')
  expect(classifyNav(at('/login'), at('/verify-email'))).toBe('morph')
  expect(classifyNav(at('/tv'), at('/login'))).toBe('morph')
  expect(classifyNav(at('/tv'), at('/library'))).toBe('swap')
  expect(classifyNav(at('/login'), at('/library'))).toBe('swap')
  expect(classifyNav(at('/library'), at('/login'))).toBe('swap')
})

it('presents play as a sheet and dismisses it', () => {
  expect(classifyNav(at('/game/1'), at('/session/1'))).toBe('present')
  expect(classifyNav(at('/session/1'), at('/game/1'))).toBe('dismiss')
  expect(classifyNav(at('/demo/session/1'), at('/demo'))).toBe('dismiss')
})

it('cuts the moves of a player paging fast and keeps the rest', () => {
  expect(motionFor('tab-forward', 5000)).toBe('tab-forward')
  expect(motionFor('tab-forward', RAPID_MS - 1)).toBe('cut')
  expect(motionFor('pop', 120)).toBe('cut')
  expect(motionFor('none', 10)).toBe('none')
  expect(motionFor('pop', 5000, true)).toBe('cut')
})

// React also starts transitions that draw no new page (the router noting a move under way, a
// lazily fetched page rendering again). They must not slide the page; the one that draws the
// new page must.
it('animates only the transition that draws the new page', async () => {
  document.body.innerHTML = '<div data-page="/library"></div>'
  const page = document.querySelector('[data-page]')!
  const seen: (string | undefined)[] = []
  document.startViewTransition = vi.fn((arg: { update: () => Promise<void> }) => {
    const done = arg.update().then(() => {
      seen.push(document.documentElement.dataset.nav)
    })
    return { ready: done, updateCallbackDone: done, finished: done }
  }) as unknown as typeof document.startViewTransition
  let listener: (state: { location: NavPath }) => void = () => {}
  startPageMotion({
    state: { location: at('/library') },
    subscribe: (fn) => {
      listener = fn
      return () => {}
    },
  })

  listener({ location: at('/details') })
  // First a transition that draws nothing new, then the one that draws the page.
  await document.startViewTransition({ update: () => {} }).finished
  await document.startViewTransition({
    update: () => {
      page.setAttribute('data-page', '/details')
    },
  }).finished
  // A later render of the same page does not play the move again.
  await document.startViewTransition({ update: () => {} }).finished

  expect(seen).toEqual(['none', 'tab-forward', 'none'])
})

// A slow screen stretches the slide into a game past RAPID_MS. B pressed while it still runs
// must not wait for it: the move cuts, which also ends the slide under way at once.
it('cuts a move that comes while the last one is still drawing', async () => {
  document.body.innerHTML = '<div data-page="/library"></div>'
  const page = document.querySelector('[data-page]')!
  let finish = () => {}
  document.startViewTransition = vi.fn((arg: { update: () => Promise<void> }) => {
    const done = arg.update()
    const finished = new Promise<void>((resolve) => (finish = resolve))
    return { ready: done, updateCallbackDone: done, finished }
  }) as unknown as typeof document.startViewTransition
  const now = vi.spyOn(performance, 'now').mockReturnValue(10_000)
  let listener: (state: { location: NavPath }) => void = () => {}
  startPageMotion({
    state: { location: at('/library') },
    subscribe: (fn) => {
      listener = fn
      return () => {}
    },
  })

  listener({ location: at('/game/1') })
  expect(document.documentElement.dataset.nav).toBe('push')
  await document.startViewTransition({
    update: () => {
      page.setAttribute('data-page', '/game/1')
    },
  }).updateCallbackDone

  // Long after the press, but the slide has not finished.
  now.mockReturnValue(12_000)
  listener({ location: at('/library') })
  expect(document.documentElement.dataset.nav).toBe('cut')

  // Once it has, a move animates again.
  finish()
  await Promise.resolve()
  now.mockReturnValue(20_000)
  listener({ location: at('/game/1') })
  expect(document.documentElement.dataset.nav).toBe('push')
  now.mockRestore()
})

// What a new page starts on its own (the light, the next screenshots) waits for the slide that
// brings it in, so the slide keeps its frames; with no move under way it starts at once.
it('holds back the work of a page that slides in until the slide has drawn', async () => {
  document.body.innerHTML = '<div data-page="/library"></div>'
  const page = document.querySelector('[data-page]')!
  let finish = () => {}
  document.startViewTransition = vi.fn((arg: { update: () => Promise<void> }) => {
    const done = arg.update()
    const finished = new Promise<void>((resolve) => (finish = resolve))
    return { ready: done, updateCallbackDone: done, finished }
  }) as unknown as typeof document.startViewTransition
  const now = vi.spyOn(performance, 'now').mockReturnValue(50_000)
  let listener: (state: { location: NavPath }) => void = () => {}
  startPageMotion({
    state: { location: at('/library') },
    subscribe: (fn) => {
      listener = fn
      return () => {}
    },
  })

  listener({ location: at('/game/1') })
  const ran: string[] = []
  afterPageMotion(() => ran.push('light'))
  await document.startViewTransition({
    update: () => {
      page.setAttribute('data-page', '/game/1')
    },
  }).updateCallbackDone
  expect(ran).toEqual([])

  finish()
  await Promise.resolve()
  await Promise.resolve()
  expect(ran).toEqual(['light'])

  afterPageMotion(() => ran.push('at once'))
  expect(ran).toEqual(['light', 'at once'])
  now.mockRestore()
})

it('lets the work of a page go when no transition draws the move', () => {
  vi.useFakeTimers()
  document.startViewTransition = undefined as unknown as typeof document.startViewTransition
  const now = vi.spyOn(performance, 'now').mockReturnValue(90_000)
  let listener: (state: { location: NavPath }) => void = () => {}
  startPageMotion({
    state: { location: at('/library') },
    subscribe: (fn) => {
      listener = fn
      return () => {}
    },
  })

  listener({ location: at('/game/2') })
  const ran: string[] = []
  afterPageMotion(() => ran.push('light'))
  vi.advanceTimersByTime(MOTION_MOST_MS - 1)
  expect(ran).toEqual([])
  vi.advanceTimersByTime(1)
  expect(ran).toEqual(['light'])
  now.mockRestore()
  vi.useRealTimers()
})
