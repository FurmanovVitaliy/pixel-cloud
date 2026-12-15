import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { authApi } from '../api/auth'
import { ApiError } from '../api/client'
import { keysApi } from '../api/keys'
import { resetCodeErrorText } from '../auth/emailMessages'
import { thisDevice } from '../auth/thisDevice'
import { AuthFrame } from '../components/AuthFrame'
import { OpenSaves } from '../components/PlayerKeys'
import { Alert, Button, Field, quietLinkClass, textLinkClass } from '../components/ui'
import { signRecovery } from '../keys/manager'
import { loginValue, recoveryCodeOf } from '../keys/password'
import { keysAfterEmailReset, keysAfterReset } from '../keys/useKeys'
import { PASSWORD_HINT, passwordError, repeatError } from '../lib/credentials'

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
  const mail = email.trim()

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
    if (mail) sendCode.mutate()
  }

  const submitReset = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    if (passwordError(password, mail) || repeatError(password, repeat)) return
    if (step === 'code' && CODE.test(code)) byCode.mutate()
    if (step === 'file' && file) byFile.mutate()
  }

  // The code reset the password, but this browser holds no key to the saves: they open here with the
  // recovery file, or the player goes on without them.
  if (byCode.isSuccess && !byCode.data) {
    return (
      <AuthFrame title="Password changed">
        <OpenSaves account={mail.toLowerCase()} />
        <p className="mt-6 text-[14px]">
          <Link to="/library" replace className={textLinkClass}>
            Go to the library
          </Link>
        </p>
      </AuthFrame>
    )
  }

  if (step === 'email') {
    return (
      <AuthFrame title="Forgot your password?">
        <form onSubmit={submitEmail} className="space-y-3" noValidate>
          <p className="mb-5 text-[14px] text-muted">We email you a code to choose a new password.</p>
          <Field
            label="Email"
            name="email"
            type="email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            error={submitted && !mail ? 'Enter your email.' : undefined}
            required
            autoFocus
          />
          <Button type="submit" className="w-full" disabled={sendCode.isPending}>
            {sendCode.isPending ? 'Sending…' : 'Email me a code'}
          </Button>
          {sendCode.error && (
            <Alert kind="error">Could not reach PixelCloud. Check the connection and try again.</Alert>
          )}
        </form>
        <p className="mt-4 text-[14px]">
          <button type="button" className={quietLinkClass} onClick={() => (mail ? go('file') : setSubmitted(true))}>
            I have a recovery file
          </button>
        </p>
        <p className="mt-6 text-[14px]">
          <Link to="/login" className={textLinkClass}>
            Back to log in
          </Link>
        </p>
      </AuthFrame>
    )
  }

  const pending = byCode.isPending || byFile.isPending
  const error =
    step === 'code' ? byCode.error && resetCodeErrorText(byCode.error) : byFile.error && fileErrorText(byFile.error)

  return (
    <AuthFrame title="New password">
      <p className="mb-5 text-[14px] text-muted">
        {step === 'code' ? 'We sent a code to ' : 'Recovery for '}
        <span className="text-ink">{mail}</span>{' '}
        <button type="button" className={quietLinkClass} onClick={() => go('email')}>
          Change
        </button>
      </p>
      <form onSubmit={submitReset} className="space-y-3" noValidate>
        {step === 'code' ? (
          <Field
            label="Code from the email"
            name="reset-code"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={8}
            value={code}
            onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
            error={errors.code}
            hint="Works for 15 minutes."
            autoFocus
          />
        ) : (
          <label className="block">
            <span className="mb-1.5 block text-[13px] font-medium text-muted">Recovery file</span>
            <input
              type="file"
              accept=".txt,text/plain"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              className="block h-12 w-full text-[14px] text-ink file:mr-3 file:h-12 file:rounded-[8px] file:border file:border-line file:bg-surface file:px-4 file:text-ink"
            />
            <span className="mt-1.5 block h-[18px] text-[13px] leading-[18px] text-danger">
              {submitted && !file ? 'Choose the file you saved.' : ''}
            </span>
          </label>
        )}
        <Field
          label="New password"
          name="new-password"
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={errors.password}
          hint={PASSWORD_HINT}
        />
        <Field
          label="Repeat the new password"
          name="repeat"
          type="password"
          autoComplete="new-password"
          value={repeat}
          onChange={(e) => setRepeat(e.target.value)}
          error={errors.repeat}
        />
        <Button type="submit" className="w-full" disabled={pending}>
          {pending ? 'Saving…' : 'Set new password'}
        </Button>
        {error && <Alert kind="error">{error}</Alert>}
      </form>
      <p className="mt-4 text-[13px] leading-snug text-muted">
        {step === 'code'
          ? 'Your saves open only in a browser where they are already open, or with your recovery file.'
          : 'The recovery file brings back your password and your saves.'}
      </p>
      <p className="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-[14px]">
        {step === 'code' ? (
          <>
            <button
              type="button"
              className={quietLinkClass}
              disabled={sendCode.isPending}
              onClick={() => sendCode.mutate()}
            >
              {sendCode.isPending ? 'Sending…' : 'Send again'}
            </button>
            <button type="button" className={quietLinkClass} onClick={() => go('file')}>
              Use recovery file
            </button>
          </>
        ) : (
          <button type="button" className={quietLinkClass} onClick={() => sendCode.mutate()}>
            Email me a code instead
          </button>
        )}
        <Link to="/login" className={textLinkClass}>
          Back to log in
        </Link>
      </p>
    </AuthFrame>
  )
}
