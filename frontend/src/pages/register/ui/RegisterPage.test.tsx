import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import { RegisterPage } from './RegisterPage'

const auth = {
  registration: vi.spyOn(authApi, 'registration'),
  register: vi.spyOn(authApi, 'register').mockResolvedValue({ success: true, message: 'ok' }),
  me: vi.spyOn(authApi, 'me').mockRejectedValue(new Error('not logged in')),
  login: vi.spyOn(authApi, 'login').mockRejectedValue(new Error('no login in this test')),
}

vi.mock('@/entities/keys/lib/password', () => ({ loginValue: async (_: string, password: string) => password }))

afterEach(() => {
  cleanup()
  auth.register.mockClear()
})

async function open() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter([{ path: '/register', element: <RegisterPage /> }], {
    initialEntries: ['/register'],
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  await act(async () => {})
}

async function fillAndSubmit() {
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'alice@example.com' } })
  fireEvent.change(screen.getByLabelText(/^Username/), { target: { value: 'alice' } })
  fireEvent.change(screen.getByLabelText(/^Password/), { target: { value: 'Correct-horse-9' } })
  fireEvent.change(screen.getByLabelText(/^Repeat password/), { target: { value: 'Correct-horse-9' } })
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Create account' }))
  })
}

// With auth's registration open the form asks for no invite and creates the account without one.
it('takes an account without an invite when registration is open', async () => {
  auth.registration.mockResolvedValue(false)
  await open()

  await waitFor(() => expect(screen.queryByLabelText(/^Invite code/)).toBeNull())
  await fillAndSubmit()

  expect(auth.register).toHaveBeenCalledWith('alice@example.com', 'alice', 'Correct-horse-9', '')
})

it('asks for the invite when registration is by invitation', async () => {
  auth.registration.mockResolvedValue(true)
  await open()

  expect(screen.getByLabelText(/^Invite code/)).toBeTruthy()
  await fillAndSubmit()

  expect(auth.register).not.toHaveBeenCalled()
  expect(screen.getByText('Ask the owner for an invite code')).toBeTruthy()
})

it('validates the current values immediately and focuses the first invalid field', async () => {
  auth.registration.mockResolvedValue(false)
  await open()
  await waitFor(() => expect(screen.queryByLabelText('Invite code')).toBeNull())
  const email = screen.getByLabelText('Email')
  fireEvent.change(email, { target: { value: 'alice@example.com' } })
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }))

  expect(email.getAttribute('aria-invalid')).toBe('false')
  expect(document.activeElement).toBe(screen.getByLabelText('Username'))
  expect(auth.register).not.toHaveBeenCalled()
})

it('returns to the rejected username and clears the server message on edit', async () => {
  auth.registration.mockResolvedValue(false)
  auth.register.mockRejectedValueOnce(new ApiError(409, { service_code: 'API-002' }))
  await open()
  await waitFor(() => expect(screen.queryByLabelText('Invite code')).toBeNull())
  await fillAndSubmit()

  const username = screen.getByLabelText('Username')
  await screen.findByText(/This username is taken/)
  expect(document.activeElement).toBe(username)
  expect(username.getAttribute('aria-invalid')).toBe('true')
  fireEvent.change(username, { target: { value: 'alice_2' } })
  await waitFor(() => expect(screen.queryByText(/This username is taken/)).toBeNull())
  expect(username.getAttribute('aria-invalid')).toBe('false')
})
