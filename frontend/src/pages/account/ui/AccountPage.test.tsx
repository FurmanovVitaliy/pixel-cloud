import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { AccountPage } from './AccountPage'

const never = vi.hoisted(() => () => new Promise<never>(() => {}))
vi.mock('@/entities/viewer/model/useMe', () => ({
  useMe: () => ({
    user: { email: 'someone.with.a.long.name@example.com', username: 'player', avatarUrl: '', role: 'USER' },
  }),
}))
vi.mock('@/features/auth/model/useLogout', () => ({ useLogout: () => ({ mutate: vi.fn(), isPending: false }) }))
vi.mock('@/shared/api/auth', () => ({ authApi: { sessions: never } }))
vi.mock('@/shared/api/games', () => ({ gamesApi: { list: never, stats: never }, sized: (u: string) => u }))
vi.mock('@/entities/game/model/useStats', () => ({ useStats: () => ({ data: undefined, isError: false }) }))
vi.mock('@/features/saves/ui/PlayerKeys', () => ({ OpenSaves: () => null }))
vi.mock('@/features/saves/ui/PasswordSection', () => ({ PasswordSection: () => null }))

afterEach(cleanup)

// On an iPhone XS the profile row is the avatar, the name with the email, and Log out: with its
// label the button left the email 116px, and even a short address was cut. A phone keeps only its
// icon, named for a screen reader, as End session does.
it('keeps Log out to its icon on a phone, named', () => {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }),
  })
  const router = createMemoryRouter([{ path: '/account', element: <AccountPage /> }], { initialEntries: ['/account'] })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  const button = screen.getByRole('button', { name: 'Log out' })
  expect(button.className.split(' ')).toContain('max-sm:w-11')
  expect(screen.getByText('Log out', { selector: 'span' }).className).toContain('max-sm:hidden')
})
