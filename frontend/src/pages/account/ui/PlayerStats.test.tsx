import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import type { Game, PlayerStats } from '@/shared/api/types'
import { PlaySection } from './PlayerStats'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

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
  const favorite = screen.getByRole('link', { name: /Favourite game/ })
  const recent = screen.getByRole('link', { name: /Last played/ })
  expect(favorite.getAttribute('href')).toBe('/game/a')
  expect(recent.getAttribute('href')).toBe('/game/b')
  expect(recent.textContent).toContain('Another title')
  expect(recent.textContent).toContain('1 h 49 min')
})

it('uses one cover and link when the favourite is also the most recent game', () => {
  const games = [{ id: 'a', name: 'Favourite', posterUrl: '/cover.jpg' }] as Game[]
  const last = { gameId: 'a', playedMs: 60000, endedAt: new Date() }
  render(
    <MemoryRouter>
      <PlaySection games={games} stats={{ ...stats, sessions: 1, favoriteGameId: 'a', last }} />
    </MemoryRouter>,
  )
  const link = screen.getByRole('link')
  expect(link.getAttribute('href')).toBe('/game/a')
  expect(link.querySelectorAll('img')).toHaveLength(1)
  expect(link.textContent).toContain('1 min')
})

it('puts a picture behind each game only where the page has the room for it', () => {
  const games = [
    { id: 'a', name: 'Favourite', screenshots: ['/a.jpg'] },
    { id: 'b', name: 'Another title', screenshots: ['/b.jpg'] },
  ] as Game[]
  const last = { gameId: 'b', playedMs: 60000, endedAt: new Date() }
  const section = (
    <MemoryRouter>
      <PlaySection games={games} stats={{ ...stats, sessions: 3, favoriteGameId: 'a', last }} />
    </MemoryRouter>
  )
  const plain = render(section)
  expect(plain.container.querySelector('.account-banner')).toBeNull()
  plain.unmount()

  const styles = window.getComputedStyle
  vi.stubGlobal('getComputedStyle', (el: Element) =>
    el.classList.contains('account-summary') ? { getPropertyValue: () => ' 1' } : styles(el),
  )
  const { container } = render(section)
  const pictures = [...container.querySelectorAll('.account-banner img')]
  expect(pictures.map((img) => img.getAttribute('src'))).toEqual(['/a.jpg', '/b.jpg'])
})
