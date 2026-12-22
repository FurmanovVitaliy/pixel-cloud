import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { PlayPage } from './PlayPage'

const page = vi.hoisted(() => ({ keys: 'loading', saving: false }))

vi.mock('@/entities/viewer/model/useMe', () => ({ useMe: () => ({ user: { email: 'p@example.com' }, error: null }) }))
vi.mock('@/entities/keys/model/useKeys', () => ({
  usePlayerKeys: () => ({ status: page.keys }),
  keysActions: {},
}))
// The session streams and the station waits for the keys: what the page shows over the game.
vi.mock('@/features/play/model/usePlaySession', () => ({
  usePlaySession: () => ({
    state: { phase: 'streaming' },
    stream: null,
    peer: null,
    pad: null,
    trust: null,
    start: 'waiting',
    older: null,
    untrusted: null,
    busy: null,
    saving: page.saving,
    inputStatus: () => ({ channel: 'none', sent: 0 }),
    streamStatus: () => null,
    sendText: () => false,
    sendInput: () => false,
    cursor: { current: null },
  }),
}))
vi.mock('@/features/touch-gamepad/model/profile', async (original) => ({
  ...(await original<typeof import('@/features/touch-gamepad/model/profile')>()),
  useTouchProfile: () => ({ profile: {}, layout: [], save: () => {} }),
}))

// jsdom has no media: the video's play only has to resolve.
HTMLMediaElement.prototype.play = () => Promise.resolve()

afterEach(() => {
  cleanup()
  page.keys = 'loading'
  page.saving = false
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

// The screens over the game (the saves' form, connecting, an ended session) are centred while they
// fit. In a phone's browser tab (375×635) the saves' form is taller than the screen and lost its
// title and its "Play without saves" to the two edges: the screen scrolls instead.
it('lets a screen over the game scroll when it is taller than the window', () => {
  renderPage()
  const column = screen.getByText('Opening your saved games').closest('[role="status"]') as HTMLElement
  expect(column.className.split(' ')).toEqual(expect.arrayContaining(['min-h-full', 'justify-center']))
  expect(column.parentElement!.className.split(' ')).toContain('overflow-y-auto')
})

// The keys go to the station once the game streams: while they wait for the copy of the game that
// just ended, the page said "This takes a few seconds" for up to a minute.
it('says the last game is being saved while the start waits for its copy', () => {
  page.keys = 'open'
  page.saving = true
  renderPage()
  expect(screen.getByText('Saving your last game')).toBeTruthy()
  expect(screen.getByText('It has just ended; its saves reach the server in a moment.')).toBeTruthy()
  expect(screen.queryByText('Opening your saved games')).toBeNull()
})

it('says the saved games are opening while the start does not wait', () => {
  page.keys = 'open'
  renderPage()
  expect(screen.getByText('Opening your saved games')).toBeTruthy()
  expect(screen.getByText('This takes a few seconds.')).toBeTruthy()
})
