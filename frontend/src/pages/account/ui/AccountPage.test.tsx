import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { preference } from '@/shared/lib/interfacePrefs'
import { AccountPage } from './AccountPage'

const never = vi.hoisted(() => () => new Promise<never>(() => {}))
const keys = vi.hoisted(() => ({
  changePassword: vi.fn(),
  makeRecovery: vi.fn(),
  usePlayerKeys: () => ({ status: 'open' }),
}))
vi.mock('@/entities/viewer/model/useMe', () => ({
  useMe: () => ({
    user: { email: 'someone.with.a.long.name@example.com', username: 'player', avatarUrl: '', role: 'USER' },
  }),
}))
vi.mock('@/features/auth/model/useLogout', () => ({ useLogout: () => ({ mutate: vi.fn(), isPending: false }) }))
vi.mock('@/shared/api/auth', () => ({
  authApi: {
    sessions: async () => [
      { sessionId: 'a', device: 'This PC', status: 'SESSION_ACTIVE', lastActivity: '' },
      { sessionId: 'b', device: 'Second PC', status: 'SESSION_ACTIVE', lastActivity: '' },
      { sessionId: 'c', device: 'Old PC', status: 'SESSION_REVOKED', lastActivity: '' },
    ],
  },
}))
vi.mock('@/shared/api/games', () => ({ gamesApi: { list: never, stats: never }, sized: (u: string) => u }))
vi.mock('@/entities/game/model/useStats', () => ({ useStats: () => ({ data: undefined, isError: false }) }))
vi.mock('@/entities/keys', () => keys)
vi.mock('@/shared/ui/ReticleGrid', () => ({ ReticleGrid: () => null }))

beforeEach(() => {
  vi.stubGlobal('matchMedia', (media: string) => ({
    matches: media.includes('reduced-motion'),
    media,
    addEventListener() {},
    removeEventListener() {},
  }))
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.clearAllMocks()
  localStorage.clear()
})

function show(url = '/account') {
  const router = createMemoryRouter([{ path: '/account', element: <AccountPage /> }], { initialEntries: [url] })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

it('keeps Log out named on small screens and shows no admin tools to players', () => {
  show()
  // A square sign as high as the other buttons, with a finger's target around it.
  expect(screen.getByRole('button', { name: 'Log out' }).className.split(' ')).toEqual(
    expect.arrayContaining(['max-sm:w-9', 'tap-44']),
  )
  expect(screen.getByText('Log out', { selector: 'span' }).className).toContain('max-sm:hidden')
  expect(screen.queryByText('Admin tools')).toBeNull()
})

it('counts active sessions, focuses Cancel on confirmation and returns focus on Escape', async () => {
  show()
  const opener = screen.getByRole('button', { name: /Active sessions/ })
  await waitFor(() => expect(opener.textContent).toContain('2 devices'))
  fireEvent.click(opener)
  expect(screen.queryByText('Old PC')).toBeNull()
  fireEvent.click(screen.getByText('Log out everywhere'))
  const cancel = screen.getByText('Cancel')
  expect(document.activeElement).toBe(cancel)
  fireEvent.keyDown(cancel, { key: 'Escape' })
  await waitFor(() => expect(document.activeElement).toBe(opener))
})

it('stores gamepad feedback and how the library looks, and leaves its view and order to its toolbar', () => {
  show()
  const button = screen.getByRole('switch', { name: 'Gamepad sounds' })
  fireEvent.click(button)
  expect(button.getAttribute('aria-checked')).toBe('false')
  expect(preference('sounds')).toBe('Off')
  expect(preference('haptics')).toBe('On')
  fireEvent.click(screen.getByText('Customize library'))
  expect(screen.queryByText('Rating')).toBeNull()
  expect(screen.queryByRole('button', { name: 'Split' })).toBeNull()
  fireEvent.click(screen.getByText('Large'))
  fireEvent.click(screen.getByText('Vivid'))
  fireEvent.click(screen.getByText('Calm'))
  expect(preference('density')).toBe('Large')
  expect(preference('grid')).toBe('Calm')
  expect(preference('light')).toBe('Vivid')
})

it('opens the Steam result and clears only its query parameter on dismissal', async () => {
  const router = show('/account?steam=linked&keep=1')
  expect(screen.getByRole('dialog').textContent).toContain('Your Steam account is linked.')
  fireEvent.click(screen.getByRole('button', { name: 'Close' }))
  await waitFor(() => expect(router.state.location.search).toBe('?keep=1'))
})

it('directs corrections to the first invalid password and does not submit', () => {
  show()
  fireEvent.click(screen.getByText('Password & encrypted saves'))
  fireEvent.click(screen.getByText('Change password'))
  expect(document.activeElement).toBe(screen.getByLabelText('Current password'))
  fireEvent.change(screen.getByLabelText('Current password'), { target: { value: 'old' } })
  fireEvent.click(screen.getByText('Change password'))
  expect(document.activeElement).toBe(screen.getByLabelText('New password'))
  expect(keys.changePassword).not.toHaveBeenCalled()
})

it('asks for the devices again after a new password, which logs the others out', async () => {
  keys.changePassword.mockResolvedValueOnce(undefined)
  const sessions = vi.spyOn(authApi, 'sessions')
  show()
  await waitFor(() => expect(sessions).toHaveBeenCalledTimes(1))
  fireEvent.click(screen.getByText('Password & encrypted saves'))
  for (const [label, value] of [
    ['Current password', 'old'],
    ['New password', 'Correct-horse-7'],
    ['Repeat password', 'Correct-horse-7'],
  ] as const)
    fireEvent.change(screen.getByLabelText(label), { target: { value } })
  fireEvent.click(screen.getByText('Change password'))
  await waitFor(() => expect(sessions).toHaveBeenCalledTimes(2))
})

it('keeps the recovery download available after closing and reopening the panel', async () => {
  keys.makeRecovery.mockResolvedValueOnce('test')
  show()
  const opener = screen.getByRole('button', { name: 'Recovery file' })
  fireEvent.click(opener)
  fireEvent.change(screen.getByLabelText('Current password'), { target: { value: 'test' } })
  fireEvent.click(screen.getByText('Create recovery file'))
  await screen.findByText('Download recovery file')
  fireEvent.click(screen.getByRole('button', { name: 'Close' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  fireEvent.click(opener)
  expect(screen.getByText('Download recovery file')).toBeTruthy()
  expect(keys.makeRecovery).toHaveBeenCalledTimes(1)
})
