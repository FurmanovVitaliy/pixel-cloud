import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import type { User } from '@/shared/api/types'
import { confirmTv, usePlayerKeys } from '@/entities/keys'
import { TvLoginPage } from './TvLoginPage'

vi.mock('@/entities/keys', () => ({
  confirmTv: vi.fn(),
  usePlayerKeys: vi.fn(),
  forgetKeys: vi.fn(),
}))

const player: User = {
  email: 'alice@example.com',
  username: 'alice',
  avatarUrl: '',
  role: 'USER',
  emailVerified: true,
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.mocked(confirmTv).mockReset()
  vi.mocked(usePlayerKeys).mockReset()
})

function open(entry: string, user?: User | null, keyStatus: 'loading' | 'open' | 'locked' | 'none' = 'open') {
  vi.mocked(usePlayerKeys).mockReturnValue({ status: keyStatus, busy: false })
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  if (user !== undefined) client.setQueryData(['me'], user)
  const router = createMemoryRouter(
    [
      { path: '/tv', element: <TvLoginPage /> },
      { path: '/login', element: <div>login screen</div> },
      { path: '/library', element: <div>library screen</div> },
    ],
    { initialEntries: [entry] },
  )
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

it('redirects guests to login while preserving the TV code', async () => {
  const router = open('/tv?code=ABCD2345', null)
  await waitFor(() => expect(router.state.location.pathname).toBe('/login'))
  expect(router.state.location.search).toBe('?next=%2Ftv%3Fcode%3DABCD2345')
})

it('confirms a QR code in one step when saves are already open', async () => {
  vi.mocked(confirmTv).mockResolvedValueOnce(undefined)
  open('/tv?code=ABCD2345', player, 'open')

  expect(screen.getByLabelText('ABCD-2345')).toBeTruthy()
  expect(screen.queryByLabelText('Password')).toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Sign in TV' }))
  await waitFor(() => expect(confirmTv).toHaveBeenCalledWith('ABCD2345', '', true))
  await screen.findByRole('heading', { name: 'TV signed in' })
  expect(screen.getByLabelText('ABCD-2345')).toBeTruthy()
})

it('formats manual code input and lets users switch between QR and manual entry', () => {
  open('/tv?code=ABCD2345', player, 'open')
  fireEvent.click(screen.getByRole('button', { name: 'Enter another' }))

  const input = screen.getByLabelText<HTMLInputElement>('TV code')
  fireEvent.change(input, { target: { value: 'wxyz 6789' } })
  expect(input.value).toBe('WXYZ-6789')

  fireEvent.click(screen.getByRole('button', { name: 'Use QR code' }))
  expect(screen.getByLabelText('ABCD-2345')).toBeTruthy()
})

it('requires the password for saves when locked, but not when signing in without saves', async () => {
  vi.mocked(confirmTv).mockResolvedValueOnce(undefined)
  open('/tv?code=ABCD2345', player, 'locked')

  const password = screen.getByLabelText<HTMLInputElement>('Password')
  fireEvent.click(screen.getByRole('button', { name: 'Sign in TV' }))
  expect(confirmTv).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(password)
  expect(screen.getByText('Enter your password.')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Sign in without saves' }))
  await waitFor(() => expect(confirmTv).toHaveBeenCalledWith('ABCD2345', '', false))
  await screen.findByText(/without saves/i)
})

it('focuses and selects the rejected manual code or password and clears errors on edit', async () => {
  vi.mocked(confirmTv)
    .mockRejectedValueOnce(new ApiError(400, { service_code: 'API-027' }))
    .mockRejectedValueOnce(new Error('The password does not open your saves'))
  open('/tv', player, 'locked')

  const code = screen.getByLabelText<HTMLInputElement>('TV code')
  const password = screen.getByLabelText<HTMLInputElement>('Password')
  fireEvent.change(code, { target: { value: 'ABCD2345' } })
  fireEvent.change(password, { target: { value: 'wrong-pass' } })
  fireEvent.click(screen.getByRole('button', { name: 'Sign in TV' }))

  await screen.findByText('This code is unknown or has expired.')
  expect(document.activeElement).toBe(code)
  expect([code.selectionStart, code.selectionEnd]).toEqual([0, 9])

  fireEvent.change(code, { target: { value: 'WXYZ6789' } })
  await waitFor(() => expect(screen.queryByText('This code is unknown or has expired.')).toBeNull())

  fireEvent.click(screen.getByRole('button', { name: 'Sign in TV' }))
  await screen.findByText(/This password does not open your saves/i)
  expect(document.activeElement).toBe(password)
  expect([password.selectionStart, password.selectionEnd]).toEqual([0, 10])
})

it('switches account by logging out while keeping the TV code in next', async () => {
  const logout = vi.spyOn(authApi, 'logout').mockResolvedValueOnce({ success: true, message: 'ok' })
  const router = open('/tv?code=ABCD2345', player, 'open')
  fireEvent.click(screen.getByRole('button', { name: 'Switch account' }))
  await waitFor(() => expect(logout).toHaveBeenCalledTimes(1))
  await waitFor(() => expect(router.state.location.pathname).toBe('/login'))
  expect(router.state.location.search).toBe('?next=%2Ftv%3Fcode%3DABCD2345')
})
