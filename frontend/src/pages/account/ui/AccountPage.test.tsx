import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { thisDevice } from '@/shared/lib/thisDevice'
import { preference } from '@/shared/lib/interfacePrefs'
import { pressPad } from '@/shared/test/pressPad'
import { AccountPage } from './AccountPage'

const never = vi.hoisted(() => () => new Promise<never>(() => {}))
const keys = vi.hoisted(() => ({
  keysActions: { forget: vi.fn() },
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
    revokeSession: vi.fn(),
    sessions: async () => [
      { sessionId: 'a', device: 'This PC', status: 'SESSION_ACTIVE', lastActivity: '' },
      { sessionId: 'b', device: 'Second PC', status: 'SESSION_ACTIVE', lastActivity: '2021-06-04' },
      { sessionId: 'c', device: 'Old PC', status: 'SESSION_REVOKED', lastActivity: '' },
      { sessionId: 'd', device: 'TV', status: 'SESSION_ACTIVE', lastActivity: '2021-06-02' },
      { sessionId: 'e', device: 'Tablet', status: 'SESSION_ACTIVE', lastActivity: '2021-06-03' },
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
  await screen.findByRole('heading', { name: 'Active sessions 4' })
  const opener = screen.getByRole('button', { name: 'View all active sessions' })
  fireEvent.click(opener)
  expect(screen.queryByText('Old PC')).toBeNull()
  fireEvent.click(screen.getByText('Log out everywhere'))
  const cancel = screen.getByText('Cancel')
  expect(document.activeElement).toBe(cancel)
  fireEvent.keyDown(cancel, { key: 'Escape' })
  await waitFor(() => expect(document.activeElement).toBe(opener))
})

it('returns from a device or a confirmation to the same row on B', async () => {
  thisDevice.set('a')
  show()
  fireEvent.click(await screen.findByRole('button', { name: 'View all active sessions' }))
  const list = within(screen.getByRole('dialog'))
  for (const [name, safe] of [
    ['This device', 'Back'],
    ['End session on Second PC', 'Cancel'],
  ] as const) {
    const row = list.getByRole('button', { name })
    fireEvent.click(row)
    expect(document.activeElement).toBe(list.getByRole('button', { name: safe }))
    pressPad('b')
    expect(document.activeElement).toBe(row)
  }
  expect(authApi.revokeSession).not.toHaveBeenCalled()
})

it('shows this device first and the two most recent others directly on the page', async () => {
  thisDevice.set('a')
  show()
  await screen.findByText('This device')
  expect(screen.queryByRole('dialog')).toBeNull()
  const rows = screen.getAllByRole('listitem').filter((el) => el.classList.contains('account-device'))
  expect(rows.map((li) => li.querySelector('p')?.textContent)).toEqual(['This PC', 'Second PC', 'Tablet'])
  expect(screen.queryByRole('button', { name: 'End session on This PC' })).toBeNull()
  expect(screen.queryByText('TV')).toBeNull()
  fireEvent.click(screen.getByText('View all'))
  expect(screen.getByText('TV')).toBeTruthy()
  expect(screen.queryByText('Old PC')).toBeNull()
})

it.each([
  [150, ['Second PC', 'Tablet'], '2 more'],
  [245, ['Second PC', 'Tablet', 'TV', 'This PC'], ''],
])('shows as many sessions as a room of %i px holds and tells of the rest', async (height, names, more) => {
  const styles = window.getComputedStyle
  vi.stubGlobal('getComputedStyle', (el: Element) =>
    el.classList.contains('account-room')
      ? { contain: 'size', getPropertyValue: (name: string) => (name === '--row' ? '36px' : '') }
      : styles(el),
  )
  const high = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(height)
  show()
  const all = await screen.findByRole('button', { name: 'View all active sessions' })
  high.mockRestore()
  const rows = screen.getAllByRole('listitem').filter((el) => el.classList.contains('account-device'))
  expect(rows.map((li) => li.querySelector('p')?.textContent)).toEqual(names)
  expect(all.textContent).toBe('View all' + more)
})

it('asks before ending a single session and leaves it alone on Cancel', async () => {
  thisDevice.set('a')
  show()
  const opener = await screen.findByRole('button', { name: 'End session on Second PC' })
  fireEvent.click(opener)
  expect(screen.getByRole('dialog').textContent).toContain('Second PC')
  fireEvent.click(screen.getByText('Cancel'))
  await waitFor(() => expect(document.activeElement).toBe(opener))
  expect(authApi.revokeSession).not.toHaveBeenCalled()
  expect(keys.keysActions.forget).not.toHaveBeenCalled()
})

it('ignores a double click, then ends only the selected session and refreshes the list', async () => {
  thisDevice.set('a')
  const sessions = vi.spyOn(authApi, 'sessions')
  show()
  fireEvent.click(await screen.findByRole('button', { name: 'End session on Second PC' }))
  const confirm = screen.getByRole('button', { name: 'End session' })
  fireEvent.click(confirm)
  expect(keys.keysActions.forget).not.toHaveBeenCalled()
  const clock = vi.spyOn(performance, 'now').mockReturnValue(performance.now() + 500)
  fireEvent.click(confirm)
  clock.mockRestore()
  await waitFor(() => expect(sessions).toHaveBeenCalledTimes(2))
  expect(keys.keysActions.forget).toHaveBeenCalledWith('b')
  expect(authApi.revokeSession).toHaveBeenCalledExactlyOnceWith('b')
})

it('opens Steam from the page before leaving for sign-in', () => {
  show()
  fireEvent.click(screen.getByRole('button', { name: 'Link Steam' }))
  expect(screen.getByRole('dialog').textContent).toContain('Continue to Steam')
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
