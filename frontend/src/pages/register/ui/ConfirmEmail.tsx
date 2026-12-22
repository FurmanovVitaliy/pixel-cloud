import { useState, type FormEvent } from 'react'
import { useEmailCode } from '@/features/auth'
import { AuthAction, AuthField, AuthScene } from '@/widgets/auth-scene'

export function ConfirmEmail({ email, onVerified }: { email: string; onVerified: () => Promise<void> }) {
  const { code, setCode, verify, resend, error } = useEmailCode(onVerified)
  const [attempt, setAttempt] = useState(0)
  const busy = verify.isPending || resend.isPending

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
      attempt={attempt}
      rejected={verify.error ? 'code' : undefined}
      alertKey={verify.error ? verify.submittedAt : resend.submittedAt}
      alert={resend.error ? error : null}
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
          error={attempt && code.length !== 6 ? 'Enter all 6 digits.' : verify.error ? (error ?? undefined) : undefined}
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
