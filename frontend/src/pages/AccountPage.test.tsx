import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { AccountPage } from './AccountPage'

const never = vi.hoisted(() => () => new Promise<never>(() => {}))
vi.mock('../auth/useMe', () => ({
  useMe: () => ({
    user: { email: 'someone.with.a.long.name@example.com', username: 'player', avatarUrl: '', role: 'USER' },
  }),
  useLogout: () => ({ mutate: vi.fn(), isPending: false }),
}))
vi.mock('../api/auth', () => ({ authApi: { sessions: never } }))
vi.mock('../api/games', () => ({ gamesApi: { list: never, stats: never }, sized: (u: string) => u }))
vi.mock('../lib/useStats', () => ({ useStats: () => ({ data: undefined, isError: false }) }))
vi.mock('../components/PlayerKeys', () => ({ OpenSaves: () => null }))
vi.mock('../components/PasswordSection', () => ({ PasswordSection: () => null }))

afterEach(cleanup)

function renderAccount() {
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
}

// On an iPhone XS the profile row is the avatar, the name with the email, and Log out: with its
// label the button left the email 116px, and even a short address was cut. A phone keeps only its
// icon, named for a screen reader, as End session does.
it('keeps Log out to its icon on a phone, named', () => {
  renderAccount()
  const button = screen.getByRole('button', { name: 'Log out' })
  expect(button.className.split(' ')).toContain('max-sm:w-11')
  expect(screen.getByText('Log out', { selector: 'span' }).className).toContain('max-sm:hidden')
})

it('allows the profile email to wrap only on a short, narrow screen', () => {
  renderAccount()
  const email = screen.getByText('someone.with.a.long.name@example.com')
  expect(email.className.split(' ')).toEqual(
    expect.arrayContaining(['truncate', 'short:max-lg:whitespace-normal', 'short:max-lg:wrap-anywhere']),
  )
})
