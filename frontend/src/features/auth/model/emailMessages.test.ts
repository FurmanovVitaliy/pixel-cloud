import { describe, expect, it } from 'vitest'
import { ApiError } from '@/shared/api/client'
import { AfterVerifyError, resetCodeErrorText, verifyErrorText } from './emailMessages'

const api = (status: number, code: string) => new ApiError(status, { message: 'x', service_code: code })

describe('the texts of the email code and link', () => {
  it('names a wrong code and a too-soon resend', () => {
    expect(verifyErrorText(api(400, 'API-025'))).toBe('This code is wrong or has expired.')
    expect(verifyErrorText(api(429, 'API-026'))).toBe('Wait a minute before asking for another code.')
    expect(verifyErrorText(new TypeError('fetch failed'))).toBe(
      'Could not reach PixelCloud. Check the connection and try again.',
    )
  })

  it('does not call a confirmed code wrong when the next step fails', () => {
    expect(verifyErrorText(new AfterVerifyError(api(503, 'API-000')))).toBe(
      'Your email is confirmed, but the next step failed. Reload the page.',
    )
  })

  it('names a dead reset link', () => {
    expect(resetCodeErrorText(api(400, 'API-025'))).toBe('This code is wrong, used or expired. Ask for a new one.')
    expect(resetCodeErrorText(api(400, 'API-000'))).toBe('Check the email, the code and the new password.')
  })
})
