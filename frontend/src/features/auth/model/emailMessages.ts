import { ApiError } from '@/shared/api/client'

// The texts the code screens show for an error.

// AfterVerifyError: the code was right and the email is confirmed; what came after failed.
export class AfterVerifyError extends Error {
  constructor(cause: unknown) {
    super('the email is confirmed; the next step failed', { cause })
  }
}

const offline = 'Could not reach PixelCloud. Check the connection and try again.'

export function verifyErrorText(err: unknown): string {
  if (err instanceof AfterVerifyError) return 'Your email is confirmed, but the next step failed. Reload the page.'
  if (err instanceof ApiError) {
    if (err.serviceCode === 'API-026') return 'Wait a minute before asking for another code.'
    return 'This code is wrong or has expired.'
  }
  return offline
}

export function resetCodeErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.serviceCode === 'API-025') return 'This code is wrong, used or expired. Ask for a new one.'
    return 'Check the email, the code and the new password.'
  }
  return offline
}
