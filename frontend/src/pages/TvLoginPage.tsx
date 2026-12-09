import { useState, type FormEvent } from 'react'
import { Navigate, useSearchParams } from 'react-router'
import { ApiError } from '../api/client'
import { useMe } from '../auth/useMe'
import { AuthFrame } from '../components/AuthFrame'
import { Alert, Button, Field } from '../components/ui'
import { confirmTv, usePlayerKeys } from '../keys/useKeys'

// The code the TV shows, with the dash that makes eight characters readable.
function shownCode(code: string): string {
  const raw = code.replace(/[-\s]/g, '').toUpperCase()
  return raw.length === 8 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw
}

function tvError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.serviceCode === 'API-027') return 'This code is unknown or has expired.'
    if (err.serviceCode === 'API-028') return 'This TV was confirmed by another account.'
    if (err.status === 401) return 'Log in on this phone first.'
  }
  if (err instanceof Error && err.message) return err.message
  return 'Could not reach PixelCloud. Check the connection and try again.'
}

// TvLoginPage is the page a phone opens from the TV's QR code: one confirmation,
// and the password when the saves are not already open on this phone. The password is typed
// here and never sent to the TV.
export function TvLoginPage() {
  const [params] = useSearchParams()
  const fromLink = params.get('code') ?? ''
  const { user } = useMe()
  const keys = usePlayerKeys(user?.email ?? '')
  const [typed, setTyped] = useState('')
  const [password, setPassword] = useState('')
  const [tried, setTried] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [done, setDone] = useState(false)

  const code = fromLink || typed
  if (user === undefined) {
    return (
      <AuthFrame title="Sign in on the TV">
        <p className="text-[14px] text-muted">Checking this phone…</p>
      </AuthFrame>
    )
  }
  if (user === null) {
    const next = fromLink ? `/tv?code=${encodeURIComponent(fromLink)}` : '/tv'
    return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />
  }

  const needsPassword = keys.status === 'none' || keys.status === 'locked'
  const waiting = user === undefined || keys.status === 'loading'

  const submit = (withSaves: boolean) => async (e?: FormEvent) => {
    e?.preventDefault()
    setTried(true)
    if (!code.trim()) return
    if (withSaves && needsPassword && !password) return
    setBusy(true)
    setError('')
    try {
      await confirmTv(code, password, withSaves)
      setDone(true)
    } catch (err) {
      setError(tvError(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame title="Sign in on the TV">
      {done ? (
        <p className="text-[15px] text-ink">The TV is signed in. You can close this page.</p>
      ) : (
        <form onSubmit={submit(true)} className="space-y-3" noValidate>
          {fromLink ? (
            <p className="text-[32px] font-bold tracking-[0.18em] text-ink">{shownCode(fromLink)}</p>
          ) : (
            <Field
              label="Code"
              name="code"
              autoComplete="one-time-code"
              autoCapitalize="characters"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              error={tried && !typed.trim() ? 'Enter the code from the TV.' : undefined}
              autoFocus
            />
          )}
          <p className="text-[14px] text-muted">The same code is on the TV.</p>
          {needsPassword && (
            <Field
              label="Password"
              name="password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              hint="It opens the saves on the TV and stays on this phone."
              error={tried && !password ? 'Enter your password.' : undefined}
            />
          )}
          <Button type="submit" className="mt-2 w-full" disabled={busy || waiting}>
            {busy ? 'Signing in…' : 'Allow'}
          </Button>
          {error && <Alert kind="error">{error}</Alert>}
          <p className="pt-2 text-[14px] text-muted">
            <button
              type="button"
              className="underline decoration-muted/40 underline-offset-4 hover:text-ink hover:decoration-ink"
              disabled={busy || waiting}
              onClick={() => void submit(false)()}
            >
              Sign in without saves
            </button>
          </p>
          {waiting && !error && <p className="text-[14px] text-muted">Checking this phone…</p>}
        </form>
      )}
    </AuthFrame>
  )
}
