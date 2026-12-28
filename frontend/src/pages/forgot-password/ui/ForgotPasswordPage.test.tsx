import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { ForgotPasswordPage } from './ForgotPasswordPage'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function open() {
  const router = createMemoryRouter([{ path: '/forgot-password', element: <ForgotPasswordPage /> }], {
    initialEntries: ['/forgot-password'],
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

it('asks for an email before switching to file recovery, without sending a reset code', () => {
  const request = vi.spyOn(authApi, 'requestPasswordReset').mockRejectedValue(new Error('unexpected request'))
  open()
  const file = screen.getByRole('button', { name: 'I have a recovery file' })
  fireEvent.click(file)
  const email = screen.getByLabelText('Email')
  expect(document.activeElement).toBe(email)
  expect(email.getAttribute('aria-invalid')).toBe('true')
  fireEvent.change(email, { target: { value: 'alice@example.com' } })
  fireEvent.click(file)
  expect(screen.getByText('Choose your recovery file (.txt)')).toBeTruthy()
  expect(request).not.toHaveBeenCalled()
})

it('preserves the email and clears a failed resend when changing recovery method', async () => {
  const request = vi
    .spyOn(authApi, 'requestPasswordReset')
    .mockResolvedValueOnce({ success: true, message: 'ok' })
    .mockRejectedValueOnce(new Error('offline'))
  open()
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'alice@example.com' } })
  fireEvent.click(screen.getByRole('button', { name: 'Email me a code' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Send again' }))
  await screen.findByRole('alert')
  expect(request).toHaveBeenCalledTimes(2)
  fireEvent.click(screen.getByRole('button', { name: 'Use recovery file' }))
  await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
  fireEvent.click(screen.getByRole('button', { name: 'Change email' }))
  expect(screen.getByLabelText<HTMLInputElement>('Email').value).toBe('alice@example.com')
})
