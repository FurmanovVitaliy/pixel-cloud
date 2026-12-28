import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { PlayPage } from './PlayPage'

const page = vi.hoisted(() => ({
  keys: 'loading',
  saving: false,
  start: 'waiting',
  endSession: vi.fn(() => Promise.resolve()),
  sendInput: () => false,
}))

vi.mock('@/entities/viewer/model/useMe', () => ({ useMe: () => ({ user: { email: 'p@example.com' }, error: null }) }))
vi.mock('@/entities/keys/model/useKeys', () => ({
  usePlayerKeys: () => ({ status: page.keys }),
  keysActions: { playWithoutSaves: () => {} },
}))
// The session streams and the station waits for the keys: what the page shows over the game.
vi.mock('@/features/play/model/usePlaySession', () => ({
  usePlaySession: () => ({
    state: { phase: 'streaming' },
    stream: null,
    peer: null,
    pad: null,
    trust: null,
    start: page.start,
    older: null,
    untrusted: null,
    busy: null,
    saving: page.saving,
    inputStatus: () => ({ channel: 'none', sent: 0 }),
    streamStatus: () => ({ state: '', candidate: '' }),
    endSession: page.endSession,
    sendInput: page.sendInput,
    cursor: { current: null },
  }),
}))
vi.mock('@/features/touch-gamepad/model/profile', async (original) => ({
  ...(await original<typeof import('@/features/touch-gamepad/model/profile')>()),
  useTouchProfile: () => ({ profile: {}, layout: [], save: () => {} }),
}))

vi.mock('@/shared/api/games', async (original) => {
  const real = await original<typeof import('@/shared/api/games')>()
  return { ...real, gamesApi: { ...real.gamesApi, get: () => new Promise(() => {}) } }
})

// jsdom has no media: the video's play only has to resolve.
HTMLMediaElement.prototype.play = () => Promise.resolve()

afterEach(() => {
  cleanup()
  page.keys = 'loading'
  page.saving = false
  page.start = 'waiting'
  page.endSession.mockClear()
})

function renderPage() {
  const router = createMemoryRouter([{ path: '/session/:gameId', element: <PlayPage /> }], {
    initialEntries: ['/session/g1'],
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

// Only one of the pages that dissolve into each other is live.
const shown = (text: string) => screen.queryAllByText(text).some((el) => !el.closest('[inert]'))

it('shows the steps of the start from the first one', () => {
  renderPage()
  expect(shown('Opening your saved games')).toBe(true)
  const steps = [...document.querySelectorAll('.play-steps li')]
  expect(steps.map((li) => li.getAttribute('data-state'))).toEqual(['now', 'next', 'next', 'next'])
  expect(screen.getByRole('button', { name: /Leave/ })).toBeTruthy()
})

// The form that opens the saves is taller than a phone's browser tab: its card scrolls, so its
// "Play without saves" is never past the edge.
it('gives the form of locked saves a card that scrolls', () => {
  page.keys = 'locked'
  renderPage()
  expect(shown('Your saves are locked')).toBe(true)
  const without = screen.getByRole('button', { name: /play without saves/i })
  expect(without.closest('.play-card')?.hasAttribute('data-pad-scroll')).toBe(true)
})

it('opens the menu with Ctrl+M and goes back to the game with Escape', async () => {
  page.keys = 'open'
  page.start = 'running'
  renderPage()
  fireEvent.keyDown(window, { code: 'KeyM', ctrlKey: true })
  const menu = await screen.findByRole('dialog', { name: 'Session menu' })
  // The focus stands on the way back to the game.
  expect(document.activeElement?.textContent).toContain('Resume')
  fireEvent.click(screen.getByRole('button', { name: 'End session' }))
  expect(shown('End the game? Its progress is saved first.')).toBe(true)
  fireEvent.keyDown(window, { key: 'Escape' })
  expect(menu.hasAttribute('inert')).toBe(false)
  fireEvent.keyDown(window, { key: 'Escape' })
  expect(!menu.isConnected || menu.hasAttribute('inert')).toBe(true)
})

it('ends the game from the menu only after the question', async () => {
  page.keys = 'open'
  page.start = 'running'
  renderPage()
  fireEvent.keyDown(window, { code: 'KeyM', ctrlKey: true })
  fireEvent.click(await screen.findByRole('button', { name: 'End session' }))
  expect(page.endSession).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'End it' }))
  expect(page.endSession).toHaveBeenCalledTimes(1)
  await waitFor(() => expect(shown('The game is closed')).toBe(true))
  expect(shown('Its saves are on the server.')).toBe(true)
})

// The keys go to the station once the game streams: while they wait for the copy of the game that
// just ended, the page said "This takes a few seconds" for up to a minute.
it('says the last game is being saved while the start waits for its copy', () => {
  page.keys = 'open'
  page.saving = true
  renderPage()
  expect(shown('Saving your last game')).toBe(true)
  expect(shown('It has just ended; its saves reach the server in a moment.')).toBe(true)
  expect(shown('Opening your saved games')).toBe(false)
})

it('says the saved games are opening while the start does not wait', () => {
  page.keys = 'open'
  renderPage()
  expect(shown('Opening your saved games')).toBe(true)
  expect(shown('The server puts your progress in place.')).toBe(true)
})

// The keys work without a click and the mouse does not: nothing on the screen told it.
it('tells how to give the game the mouse until the game holds it', () => {
  page.keys = 'open'
  page.start = 'running'
  let held: Element | null = null
  Object.defineProperty(document, 'pointerLockElement', { configurable: true, get: () => held })
  const lock = (el: Element | null) => {
    held = el
    fireEvent(document, new Event('pointerlockchange'))
  }
  try {
    renderPage()
    const hint = 'Click the game to use the mouse'
    expect(shown(hint)).toBe(true)
    lock(document.querySelector('video'))
    expect(shown(hint)).toBe(false)
    lock(null)
    expect(shown(hint)).toBe(true)
  } finally {
    Reflect.deleteProperty(document, 'pointerLockElement')
  }
})

it('says nothing of a mouse where the game is played by touch', () => {
  page.keys = 'open'
  page.start = 'running'
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query === '(pointer: coarse)',
    addEventListener: () => {},
    removeEventListener: () => {},
  }))
  try {
    renderPage()
    expect(shown('PixelCloud plays best with a gamepad. Connect one and press any button.')).toBe(true)
    expect(shown('Click the game to use the mouse')).toBe(false)
  } finally {
    vi.unstubAllGlobals()
  }
})
