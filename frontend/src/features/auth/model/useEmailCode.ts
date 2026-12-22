import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { authApi } from '@/shared/api/auth'
import { AfterVerifyError, verifyErrorText } from './emailMessages'

export function useEmailCode(onVerified: () => void | Promise<void>) {
  const [code, setCode] = useState('')
  const verify = useMutation({
    mutationFn: async () => {
      await authApi.verifyEmail(code.trim())
      // A failure past this point is not a wrong code: the email is already confirmed.
      await Promise.resolve(onVerified()).catch((err: unknown) => {
        throw new AfterVerifyError(err)
      })
    },
  })
  const resend = useMutation({ mutationFn: () => authApi.resendVerification() })

  const error = verify.error ?? resend.error
  return { code, setCode, verify, resend, error: error ? verifyErrorText(error) : null }
}
