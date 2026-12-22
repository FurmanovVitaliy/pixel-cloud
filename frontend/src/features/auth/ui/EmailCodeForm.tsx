import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { authApi } from '@/shared/api/auth'
import { AfterVerifyError, verifyErrorText } from '../model/emailMessages'
import { Alert, Button, Field } from '@/shared/ui'

// EmailCodeForm asks for the 6-digit code emailed to a new account: at registration and
// for an account that logs in before confirming.
export function EmailCodeForm({ email, onVerified }: { email: string; onVerified: () => void | Promise<void> }) {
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

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (/^\d{6}$/.test(code.trim())) verify.mutate()
  }

  const error = verify.error ?? resend.error
  return (
    <form onSubmit={submit} className="space-y-3" noValidate>
      <p className="mb-5 text-[14px] text-muted">
        We sent a 6-digit code to <span className="font-semibold text-ink">{email}</span>. It works for 15 minutes.
      </p>
      <Field
        label="Code"
        name="code"
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={6}
        value={code}
        onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
        hint="Check the spam folder too."
        autoFocus
      />
      <Button type="submit" className="mt-2 w-full" disabled={verify.isPending || code.length !== 6}>
        {verify.isPending ? 'Checking…' : 'Confirm'}
      </Button>
      <Button
        type="button"
        variant="quiet"
        className="w-full"
        disabled={resend.isPending}
        onClick={() => resend.mutate()}
      >
        {resend.isPending ? 'Sending…' : 'Send the code again'}
      </Button>
      {error ? (
        <Alert kind="error">{verifyErrorText(error)}</Alert>
      ) : (
        resend.isSuccess && <Alert kind="success">A new code is on its way.</Alert>
      )}
    </form>
  )
}
