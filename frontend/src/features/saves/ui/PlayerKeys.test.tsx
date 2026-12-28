import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { OpenSaves } from './PlayerKeys'

const actions = vi.hoisted(() => ({
  openWithPassword: vi.fn(async () => true),
  openWithRecovery: vi.fn(async () => true),
}))

vi.mock('@/entities/keys/model/useKeys', () => ({
  keysActions: actions,
  usePlayerKeys: () => ({ status: 'locked', busy: false }),
}))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

// After a password reset by email in a browser that keeps no key, the new password opens
// nothing: the recovery code opens the saves and seals them under the new password, or the
// player plays without them.
it('opens locked saves with the recovery code and the new password', async () => {
  render(<OpenSaves account="alice@example.com" />)

  fireEvent.change(screen.getByLabelText(/Recovery code/), { target: { value: ' ABCD-EFGH ' } })
  fireEvent.change(screen.getByLabelText('Your password'), { target: { value: 'new password' } })
  await act(async () => {
    fireEvent.submit(screen.getByLabelText('Your password').closest('form')!)
  })

  expect(actions.openWithRecovery).toHaveBeenCalledWith('ABCD-EFGH', 'new password')
  expect(actions.openWithPassword).not.toHaveBeenCalled()
})

it('opens locked saves with the password alone when no code is given', async () => {
  render(<OpenSaves account="alice@example.com" />)

  fireEvent.change(screen.getByLabelText('Your password'), { target: { value: 'pw' } })
  await act(async () => {
    fireEvent.submit(screen.getByLabelText('Your password').closest('form')!)
  })

  expect(actions.openWithPassword).toHaveBeenCalledWith('pw')
  expect(actions.openWithRecovery).not.toHaveBeenCalled()
})

it('offers to play without saves', () => {
  const onWithoutSaves = vi.fn()
  render(<OpenSaves account="alice@example.com" onWithoutSaves={onWithoutSaves} />)

  fireEvent.click(screen.getByRole('button', { name: 'Play without saves' }))

  expect(onWithoutSaves).toHaveBeenCalledOnce()
})
