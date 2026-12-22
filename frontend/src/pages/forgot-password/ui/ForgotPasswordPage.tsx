import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { authApi } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import { keysApi } from '@/shared/api/keys'
import { resetCodeErrorText } from '@/features/auth'
import { thisDevice } from '@/shared/lib/thisDevice'
import { AuthAction, AuthScene, AuthSwitch, PasswordPair } from '@/widgets/auth-scene'
import { OpenSaves } from '@/features/saves'
import { Field, textLinkClass } from '@/shared/ui'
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
  const [email, setEmail] = useState('')
  const [code, setCode] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [submitted, setSubmitted] = useState(false)
  // Counts the submits: a field still in error shakes on each.
  const [attempt, setAttempt] = useState(0)
  const mail = email.trim()

  // "I have a recovery file" asks for the email first, as an empty submit does.
  const submitEmpty = () => {
    setSubmitted(true)
    setAttempt((n) => n + 1)
  }

  const go = (next: Step) => {
    setStep(next)
    setSubmitted(false)
  }

  const sendCode = useMutation({
    mutationFn: () => authApi.requestPasswordReset(mail),
    onSuccess: () => go('code'),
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

  const errors = submitted
    ? {
        code: step === 'code' && !CODE.test(code) ? 'The code has 8 digits.' : undefined,
        password: passwordError(password, mail),
        repeat: repeatError(password, repeat),
      }
    : {}

  const submitEmail = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    setAttempt((n) => n + 1)
    if (mail) sendCode.mutate()
  }

  const submitReset = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    setAttempt((n) => n + 1)
    if (passwordError(password, mail) || repeatError(password, repeat)) return
    if (step === 'code' && CODE.test(code)) byCode.mutate()
    if (step === 'file' && file) byFile.mutate()
  }

  // The code reset the password, but this browser holds no key to the saves: they open here with the
  // recovery file, or the player goes on without them.
  if (byCode.isSuccess && !byCode.data) {
    return (
      <AuthScene title="Password changed" status="Your saves open with your recovery file.">
        <OpenSaves account={mail.toLowerCase()} />
        <p className="mt-5 text-[14px]">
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
        nav={<AuthSwitch here="Recovery" />}
        title="Forgot your password?"
        alert={sendCode.error ? 'Could not reach PixelCloud. Check the connection and try again.' : null}
        alertKey={sendCode.submittedAt}
        actions={<AuthAction form="email-form" busy={sendCode.isPending} label="Email me a code" busyLabel="Sending" />}
      >
        <form id="email-form" onSubmit={submitEmail} noValidate>
          <Field
            inset
            label="Email"
            name="email"
            type="email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            error={submitted && !mail ? 'Enter your email.' : undefined}
            attempt={attempt}
            aside={
              <button type="button" className={quiet} onClick={() => (mail ? go('file') : submitEmpty())}>
                I have a recovery file
              </button>
            }
            required
            autoFocus
          />
        </form>
      </AuthScene>
    )
  }

  const pending = byCode.isPending || byFile.isPending
  const error =
    step === 'code' ? byCode.error && resetCodeErrorText(byCode.error) : byFile.error && fileErrorText(byFile.error)

  return (
    <AuthScene
      nav={<AuthSwitch here="Recovery" />}
      title="New password"
      alert={error || null}
      alertKey={step === 'code' ? byCode.submittedAt : byFile.submittedAt}
      actions={
        <>
          <AuthAction form="reset-form" busy={pending} label="Set new password" busyLabel="Saving" />
          {/* The ways off this step: short links under the action, no sentence to read first. */}
          <p className="mt-3 flex justify-center gap-5 text-[13px] leading-5">
            <button type="button" className={quiet} onClick={() => go('email')}>
              Change email
            </button>
            {step === 'code' ? (
              <button type="button" className={quiet} onClick={() => go('file')}>
                Use the recovery file
              </button>
            ) : (
              <button type="button" className={quiet} onClick={() => sendCode.mutate()}>
                Email me a code instead
              </button>
            )}
          </p>
        </>
      }
    >
      <form id="reset-form" onSubmit={submitReset} noValidate className="grid gap-y-2">
        {step === 'code' ? (
          <Field
            inset
            label="Code from the email"
            name="reset-code"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={8}
            value={code}
            onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
            error={errors.code}
            hint={`Sent to ${mail}`}
            attempt={attempt}
            aside={
              <button type="button" className={quiet} disabled={sendCode.isPending} onClick={() => sendCode.mutate()}>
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
            error={submitted && !file ? 'Choose the file you saved.' : undefined}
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
          attempt={attempt}
        />
      </form>
    </AuthScene>
  )
}

// A small link-like control in a note or a line of text: a finger gets a target around it.
const quiet =
  'hit-area shrink-0 font-semibold text-muted underline decoration-muted/40 underline-offset-4 transition-colors duration-(--dur-2) ease-out-expo hover:text-ink active:text-ink disabled:opacity-50'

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
    <div>
      <label
        className={`press relative flex h-[52px] cursor-pointer flex-col justify-center rounded-[12px] border bg-surface px-4 transition-[border-color,transform] duration-(--dur-2) ease-out-expo hover:border-ice/25 has-[:focus-visible]:border-ice/70 short:h-12 ${error ? 'border-danger' : 'border-line'}`}
      >
        <span className="text-[12px] leading-4 font-semibold text-muted">Recovery file</span>
        <span className={`truncate text-[15px] leading-6 ${file ? 'text-ink' : 'text-faint'}`}>
          {file ? file.name : 'Choose the .txt file you saved'}
        </span>
        <input
          type="file"
          accept=".txt,text/plain"
          aria-invalid={!!error}
          onChange={(e) => onFile(e.target.files?.[0] ?? null)}
          className="sr-only"
        />
      </label>
      <div className={`mt-1 h-4 truncate text-[12px] leading-4 ${error ? 'text-danger' : 'text-faint'}`}>
        {error ?? `For ${mail}`}
      </div>
    </div>
  )
}
