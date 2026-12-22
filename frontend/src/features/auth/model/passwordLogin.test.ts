import { afterEach, describe, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import { loginValue } from '@/entities/keys/lib/password'
import { passwordLogin } from './passwordLogin'

const session = { user: { email: 'alice@example.com' } } as never

describe('passwordLogin', () => {
  afterEach(() => vi.restoreAllMocks())

  it('logs in with the derived value', async () => {
    const login = vi.spyOn(authApi, 'login').mockResolvedValue(session)
    await passwordLogin('alice@example.com', 'hunter22')
    expect(login).toHaveBeenCalledWith('alice@example.com', await loginValue('alice@example.com', 'hunter22'))
  })

  it('never sends the password on a failed login', async () => {
    for (const err of [new ApiError(401, { service_code: 'API-003' }), new ApiError(403, {})]) {
      const login = vi.spyOn(authApi, 'login').mockRejectedValue(err)
      await expect(passwordLogin('alice@example.com', 'hunter22')).rejects.toThrow()
      expect(login).toHaveBeenCalledTimes(1)
      vi.restoreAllMocks()
    }
  })
})
