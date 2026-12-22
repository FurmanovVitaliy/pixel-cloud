import { useState, type FormEvent, type ReactNode } from 'react'
import { AfterVerifyError, useEmailCode } from '@/features/auth'
import { AuthAction } from './AuthAction'
import { AuthField } from './AuthField'
import { AuthScene } from './AuthScene'

export function ConfirmEmail({
  email,
  onVerified,
  nav,
  busy: extraBusy = false,
}: {
  email: string
  onVerified: () => Promise<void>
  nav?: ReactNode
  busy?: boolean
}) {
  const { code, setCode, verify, resend, error } = useEmailCode(onVerified)
  const [attempt, setAttempt] = useState(0)
  const busy = verify.isPending || resend.isPending || extraBusy
  const afterVerify = verify.error instanceof AfterVerifyError
  const codeRejected = !!verify.error && !afterVerify

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (busy) return
    setAttempt((n) => n + 1)
    if (code.length === 6) verify.mutate()
  }

  return (
    <AuthScene
      title="Check your email"
      status={
        <>
          We sent a code to <strong>{email}.</strong> It expires in 15 minutes.
        </>
      }
      nav={nav}
      attempt={attempt}
      rejected={codeRejected ? 'code' : undefined}
      alertKey={verify.error ? verify.submittedAt : resend.submittedAt}
      alert={afterVerify || resend.error ? error : null}
      actions={<AuthAction form="confirm-form" label="Confirm email" busy={verify.isPending} busyLabel="Checking" />}
    >
      <form id="confirm-form" onSubmit={submit} inert={busy} noValidate>
        <AuthField
          label="Verification code"
          name="code"
          placeholder="6-digit code"
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={6}
          value={code}
          onChange={(event) => {
            if (verify.error) verify.reset()
            if (resend.error) resend.reset()
            setCode(event.target.value.replace(/\D/g, ''))
          }}
          hint={resend.isSuccess ? 'A new code is on its way.' : 'Check your spam folder too.'}
          error={attempt && code.length !== 6 ? 'Enter all 6 digits.' : codeRejected ? (error ?? undefined) : undefined}
          aside={
            <button
              type="button"
              className="auth-link hit-area"
              disabled={busy}
              onClick={() => {
                verify.reset()
                resend.mutate(undefined, {
                  onSuccess: () => {
                    setCode('')
                    setAttempt(0)
                  },
                })
              }}
            >
              {resend.isPending ? 'Sending…' : 'Send again'}
            </button>
          }
          autoFocus
        />
      </form>
    </AuthScene>
  )
}
