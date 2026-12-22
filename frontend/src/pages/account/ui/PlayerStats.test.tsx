import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it } from 'vitest'
import type { Game, PlayerStats } from '@/shared/api/types'
import { PlaySection } from './PlayerStats'

afterEach(cleanup)

const stats: PlayerStats = {
  playedMs: 0,
  hostedMs: 0,
  sessions: 0,
  favoriteGameId: '',
  last: null,
  guests: 0,
  points: 0,
  badges: [{ id: 'player-10h', progress: 4, goal: 10, earned: false, reward: 25 }],
}

it('links a new player to the library and explains an unearned badge on demand', () => {
  render(
    <MemoryRouter>
      <PlaySection games={[]} stats={stats} />
    </MemoryRouter>,
  )
  expect(screen.getByRole('link').getAttribute('href')).toBe('/library')
  expect(screen.queryByRole('dialog')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: /10 h played/ }))
  const panel = screen.getByRole('dialog', { name: '10 h played' })
  expect(panel.textContent).toContain('4 / 10 · +25 pixels')
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Close' }))
})

it('identifies the last game separately when it differs from the favourite', () => {
  const games = [
    { id: 'a', name: 'Favourite' },
    { id: 'b', name: 'Another title' },
  ] as Game[]
  const last = { gameId: 'b', playedMs: 109 * 60000, endedAt: new Date() }
  render(
    <MemoryRouter>
      <PlaySection games={games} stats={{ ...stats, sessions: 3, favoriteGameId: 'a', last }} />
    </MemoryRouter>,
  )
  const link = screen.getByRole('link')
  expect(link.getAttribute('href')).toBe('/game/a')
  expect(link.textContent).toContain('Last session · Another title · 1 h 49 min')
})
