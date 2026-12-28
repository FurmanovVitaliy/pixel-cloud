import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { FileUp } from 'lucide-react'
import { Link, useLocation, useNavigate } from 'react-router'
import { authApi, credentialRules } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import { keysApi } from '@/shared/api/keys'
import { resetCodeErrorText } from '@/features/auth'
import { thisDevice } from '@/shared/lib/thisDevice'
import { AuthAction, AuthField, AuthScene, AuthSwitch, PasswordPair } from '@/widgets/auth-scene'
import { OpenSaves } from '@/features/saves'
import { textLinkClass } from '@/shared/ui'
import { PixelDots } from '@/shared/ui/PixelDots'
import { signRecovery, loginValue, recoveryCodeOf, keysAfterEmailReset, keysAfterReset } from '@/entities/keys'
import { PASSWORD_HINT, passwordError, repeatError } from '@/shared/lib/credentials'

// A lost password comes back by an emailed code, or with the recovery file: the file's
// key opens the hub's challenge, and only it also opens the saves the site keeps. One way at a
// time, step by step, so the page fits the screen.

const CODE = /^\d{8}$/

type Step = 'email' | 'code' | 'file'

function fileErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 403 || err.status === 401) return 'This recovery file does not open this account.'
    if (err.status === 400) return 'Check the email and the new password.'
  }
  if (err instanceof Error && !(err instanceof ApiError)) return err.message
  return 'Could not reach PixelCloud. Check the connection and try again.'
}

export function ForgotPasswordPage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [step, setStep] = useState<Step>('email')
  const { state } = useLocation()
  const [email, setEmail] = useState<string>(typeof state?.email === 'string' ? state.email : '')
  const [code, setCode] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [attempt, setAttempt] = useState(0)
  const mail = email.trim()
  const emailError = !mail
    ? 'Enter your email.'
    : !credentialRules.email.test(mail)
      ? 'Enter a valid email address.'
      : undefined

  const checkEmail = () => {
    setAttempt((n) => n + 1)
    return !emailError
  }

  const go = (next: Step) => {
    setStep(next)
    byCode.reset()
    byFile.reset()
    setAttempt(0)
  }

  const sendCode = useMutation({
    mutationFn: () => authApi.requestPasswordReset(mail),
    onSuccess: () => {
      setCode('')
      go('code')
    },
  })

  // The browser logs in with the new password; the saves open here only if this browser holds a
  // key (byCode gives false otherwise) or with the file.
  const login = async (value: string) => {
    const session = await authApi.login(mail, value)
    queryClient.setQueryData(['me'], session.user)
    // The login's answer names the player but not their linked Steam account: /auth/me does,
    // asked again at once rather than after the minute the answer counts as fresh.
    void queryClient.invalidateQueries({ queryKey: ['me'] })
    thisDevice.set(session.sessionId)
    return session.user.email
  }

  const byCode = useMutation({
    mutationFn: async () => {
      const value = await loginValue(mail, password)
      await authApi.resetPasswordByCode(mail, code, value)
      return keysAfterEmailReset(await login(value), password)
    },
    onSuccess: (moved) => {
      if (moved) navigate('/library', { replace: true })
    },
  })

  const byFile = useMutation({
    mutationFn: async () => {
      const recovery = recoveryCodeOf(await file!.text())
      const value = await loginValue(mail, password)
      const challenge = await keysApi.recoveryChallenge(mail)
      const signed = await signRecovery(challenge, recovery, value)
      await keysApi.recover(mail, signed.challenge, signed.signature, value)
      await keysAfterReset(await login(value), recovery, password)
    },
    onSuccess: () => navigate('/library', { replace: true }),
  })

  const errors =
    attempt > 0
      ? {
          code: step === 'code' && !CODE.test(code) ? 'The code has 8 digits.' : undefined,
          password: passwordError(password, mail),
          repeat: repeatError(password, repeat),
        }
      : {}

  const submitEmail = (e: FormEvent) => {
    e.preventDefault()
    if (!sendCode.isPending && checkEmail()) sendCode.mutate()
  }

  const submitReset = (e: FormEvent) => {
    e.preventDefault()
    setAttempt((n) => n + 1)
    if (pending || passwordError(password, mail) || repeatError(password, repeat)) return
    if (step === 'code' && CODE.test(code)) byCode.mutate()
    if (step === 'file' && file) byFile.mutate()
  }

  // The code reset the password, but this browser holds no key to the saves: they open here with the
  // recovery file, or the player goes on without them.
  if (byCode.isSuccess && !byCode.data) {
    return (
      <AuthScene title="Password changed" status="To open your saved games, use your recovery file and new password.">
        <OpenSaves account={mail.toLowerCase()} afterReset />
        <p className="auth-library">
          <Link to="/library" replace className={textLinkClass}>
            Go to the library
          </Link>
        </p>
      </AuthScene>
    )
  }

  if (step === 'email') {
    return (
      <AuthScene
        attempt={attempt}
        nav={<AuthSwitch />}
        title="Reset password"
        status="Enter your account email to get a reset code."
        alert={sendCode.error ? 'Could not reach PixelCloud. Check the connection and try again.' : null}
        alertKey={sendCode.submittedAt}
        actions={<AuthAction form="email-form" busy={sendCode.isPending} label="Email me a code" busyLabel="Sending" />}
      >
        <form inert={sendCode.isPending} id="email-form" onSubmit={submitEmail} noValidate>
          <AuthField
            label="Email"
            name="email"
            type="email"
            placeholder="you@example.com"
            autoComplete="email"
            value={email}
            onChange={(e) => {
              setEmail(e.target.value)
              setCode('')
              setFile(null)
              if (sendCode.isError) sendCode.reset()
            }}
            error={attempt ? emailError : undefined}
            aside={
              <button
                type="button"
                className="auth-link hit-area"
                disabled={sendCode.isPending}
                onClick={() => {
                  if (checkEmail()) {
                    sendCode.reset()
                    go('file')
                  }
                }}
              >
                I have a recovery file
              </button>
            }
            autoFocus
          />
        </form>
      </AuthScene>
    )
  }

  const pending = byCode.isPending || byFile.isPending || sendCode.isPending
  const error =
    step === 'code' ? byCode.error && resetCodeErrorText(byCode.error) : byFile.error && fileErrorText(byFile.error)

  return (
    <AuthScene
      attempt={attempt}
      nav={<AuthSwitch />}
      title="New password"
      key={step}
      alert={sendCode.error ? 'Could not send the code. Try again.' : error || null}
      alertKey={sendCode.error ? sendCode.submittedAt : step === 'code' ? byCode.submittedAt : byFile.submittedAt}
      actions={
        <>
          <AuthAction form="reset-form" busy={pending} label="Set new password" busyLabel="Saving" />
          {/* The ways off this step: short links under the action, no sentence to read first. */}
          <p className="auth-alternatives">
            <button
              type="button"
              className="auth-link hit-area"
              disabled={pending}
              onClick={() => {
                sendCode.reset()
                go('email')
              }}
            >
              Change email
            </button>
            {step === 'code' ? (
              <button
                type="button"
                className="auth-link hit-area"
                disabled={pending}
                onClick={() => {
                  sendCode.reset()
                  go('file')
                }}
              >
                Use recovery file
              </button>
            ) : (
              <button type="button" className="auth-link hit-area" disabled={pending} onClick={() => sendCode.mutate()}>
                Use email code
              </button>
            )}
          </p>
        </>
      }
    >
      <form
        id="reset-form"
        inert={pending}
        onSubmit={submitReset}
        noValidate
        onChange={() => {
          if (byCode.isError) byCode.reset()
          if (byFile.isError) byFile.reset()
          if (sendCode.isError) sendCode.reset()
        }}
      >
        {step === 'code' ? (
          <AuthField
            label="Code from the email"
            name="reset-code"
            placeholder="8-digit code"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={8}
            value={code}
            onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
            error={errors.code}
            hint={`Sent to ${mail}`}
            aside={
              <button type="button" className="auth-link hit-area" disabled={pending} onClick={() => sendCode.mutate()}>
                {sendCode.isPending ? (
                  <>
                    Sending <PixelDots />
                  </>
                ) : (
                  'Send again'
                )}
              </button>
            }
            autoFocus
          />
        ) : (
          <FilePick
            mail={mail}
            file={file}
            onFile={setFile}
            error={attempt && !file ? 'Choose the file you saved.' : undefined}
          />
        )}
        <PasswordPair
          password={password}
          repeat={repeat}
          onPassword={setPassword}
          onRepeat={setRepeat}
          passwordError={errors.password}
          repeatError={errors.repeat}
          hint={PASSWORD_HINT}
          labels={['New password', 'Repeat password']}
          names={['new-password', 'repeat']}
        />
      </form>
    </AuthScene>
  )
}

// The recovery file, picked in a box like the fields beside it: the label inside, the file's name
// once one is picked.
function FilePick({
  mail,
  file,
  onFile,
  error,
}: {
  // The account the file is for, said under the box.
  mail: string
  file: File | null
  onFile: (f: File | null) => void
  error?: string
}) {
  return (
    <div className="auth-field" data-invalid={!!error || undefined}>
      <div className="auth-label">
        <label htmlFor="recovery-file">Recovery file</label>
      </div>
      <label className="auth-input auth-file">
        <FileUp size={18} aria-hidden />
        <span className="truncate">{file ? file.name : 'Choose your recovery file (.txt)'}</span>
        <input
          id="recovery-file"
          type="file"
          accept=".txt,text/plain"
          aria-invalid={!!error}
          aria-describedby="file-note"
          onChange={(e) => onFile(e.target.files?.[0] ?? null)}
        />
      </label>
      <div className="auth-note truncate" id="file-note" aria-live="polite">
        {error ?? `For ${mail}`}
      </div>
    </div>
  )
}
