import { useState, type FormEvent } from 'react'
import { Check, Tv } from 'lucide-react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router'
import { useLogout } from '@/features/auth'
import { ApiError } from '@/shared/api/client'
import { useMe } from '@/entities/viewer'
import { confirmTv, usePlayerKeys } from '@/entities/keys'
import { AuthAction, AuthField, AuthLoading, AuthScene } from '@/widgets/auth-scene'

type TvFailure = { target: 'code' | 'password' | 'alert'; text: string; at: number }

function cleanCode(value: string): string {
  return value
    .replace(/[^a-zA-Z0-9]/g, '')
    .toUpperCase()
    .slice(0, 8)
}

// The code the TV shows, split into two 4-character halves for quick comparison.
function shownCode(value: string): string {
  const raw = cleanCode(value)
  return raw.length > 4 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw
}

function classifyError(err: unknown, withSaves: boolean, needsPassword: boolean): Omit<TvFailure, 'at'> {
  if (err instanceof ApiError) {
    if (err.serviceCode === 'API-027') return { target: 'code', text: 'This code is unknown or has expired.' }
    if (err.serviceCode === 'API-028') return { target: 'code', text: 'This TV was confirmed by another account.' }
    if (err.status === 401) return { target: 'alert', text: 'Log in on this device first.' }
    return { target: 'alert', text: 'Could not reach PixelCloud. Check the connection and try again.' }
  }
  if (err instanceof TypeError) {
    return { target: 'alert', text: 'Could not reach PixelCloud. Check the connection and try again.' }
  }
  if (err instanceof Error && err.message) {
    if (withSaves && needsPassword && /password/i.test(err.message)) {
      return {
        target: 'password',
        text: 'This password does not open your saves. Check it, or sign in without saves.',
      }
    }
    return { target: 'alert', text: err.message }
  }
  return { target: 'alert', text: 'Could not reach PixelCloud. Check the connection and try again.' }
}

// TvLoginPage is the page a phone opens from the TV's QR code: one confirmation,
// and the password when the saves are not already open on this device. The password is typed
// here and never sent to the TV.
export function TvLoginPage() {
  const [params] = useSearchParams()
  const fromLink = params.get('code') ?? ''
  const { user } = useMe()
  const navigate = useNavigate()
  const logout = useLogout()
  const keys = usePlayerKeys(user?.email ?? '')
  const [manual, setManual] = useState(!fromLink)
  const [typed, setTyped] = useState('')
  const [password, setPassword] = useState('')
  const [attempt, setAttempt] = useState(0)
  const [checkPassword, setCheckPassword] = useState(true)
  const [pending, setPending] = useState<'saves' | 'nosaves' | null>(null)
  const [failure, setFailure] = useState<TvFailure | null>(null)
  const [done, setDone] = useState<'saves' | 'nosaves' | null>(null)

  const useLink = !!fromLink && !manual
  const activeCode = useLink ? fromLink : typed
  const cleanActive = cleanCode(activeCode)
  const next = fromLink ? `/tv?code=${encodeURIComponent(fromLink)}` : '/tv'

  if (user === undefined) return <AuthLoading label="Checking your login" />
  if (user === null) return <Navigate to={`/login?next=${encodeURIComponent(next)}`} replace />

  const needsPassword = keys.status === 'none' || keys.status === 'locked'
  const waiting = keys.status === 'loading'
  const busy = pending !== null || logout.isPending

  const codeLocalError = !useLink
    ? !cleanActive
      ? 'Enter the code from the TV.'
      : cleanActive.length !== 8
        ? 'Enter all 8 characters.'
        : undefined
    : undefined
  const passwordLocalError = needsPassword && !password ? 'Enter your password.' : undefined

  const submit = async (withSaves: boolean) => {
    if (busy || waiting) return
    setCheckPassword(withSaves)
    setAttempt((n) => n + 1)
    setFailure(null)
    if (codeLocalError) return
    if (withSaves && passwordLocalError) return
    setPending(withSaves ? 'saves' : 'nosaves')
    try {
      await confirmTv(activeCode, password, withSaves)
      setDone(withSaves ? 'saves' : 'nosaves')
    } catch (err) {
      setFailure({ ...classifyError(err, withSaves, needsPassword), at: Date.now() })
    } finally {
      setPending(null)
    }
  }

  const onFormSubmit = (e: FormEvent) => {
    e.preventDefault()
    void submit(true)
  }

  if (done) {
    const doneFormatted = shownCode(activeCode)
    const doneHalves = cleanActive.length === 8 ? [doneFormatted.slice(0, 4), doneFormatted.slice(5)] : null
    return (
      <AuthScene
        title="TV signed in"
        status={
          done === 'saves'
            ? 'Your TV is ready to play. You can close this page.'
            : 'Signed in without saves. You can close this page.'
        }
        nav={
          <nav className="auth-switch" aria-label="Account">
            <Link to="/library">Open library</Link>
          </nav>
        }
      >
        <div className="auth-tv-done" role="status">
          <span className="auth-tv-done-mark" aria-hidden>
            <Check size={16} strokeWidth={2.5} />
          </span>
          <div className="auth-tv-done-copy">
            <strong aria-label={doneFormatted}>
              {doneHalves ? (
                <>
                  <span>{doneHalves[0]}</span>
                  <i aria-hidden />
                  <span>{doneHalves[1]}</span>
                </>
              ) : (
                doneFormatted
              )}
            </strong>
            <span>Signed in as {user.username}</span>
          </div>
        </div>
      </AuthScene>
    )
  }

  const codeError = (attempt ? codeLocalError : undefined) ?? (failure?.target === 'code' ? failure.text : undefined)
  const passwordError =
    (attempt && checkPassword ? passwordLocalError : undefined) ??
    (failure?.target === 'password' ? failure.text : undefined)
  const rejected = failure?.target === 'code' ? 'tv-code' : failure?.target === 'password' ? 'password' : undefined
  const formatted = shownCode(fromLink)
  const halves = cleanCode(fromLink).length === 8 ? [formatted.slice(0, 4), formatted.slice(5)] : null

  return (
    <AuthScene
      title="Sign in on TV"
      status={
        <>
          Signing in as <strong>{user.username}.</strong>
        </>
      }
      attempt={attempt}
      rejected={rejected}
      alert={failure?.target === 'alert' ? failure.text : null}
      alertKey={failure?.at}
      actions={
        <>
          <AuthAction
            form="tv-form"
            busy={busy || waiting}
            label="Sign in TV"
            busyLabel={waiting ? 'Checking' : 'Signing in'}
          />
          <p className="auth-alternatives">
            <button
              type="button"
              className="auth-link hit-area"
              disabled={busy || waiting}
              onClick={() => void submit(false)}
            >
              Sign in without saves
            </button>
          </p>
        </>
      }
      nav={
        <nav className="auth-switch" aria-label="Account">
          Wrong account?
          <button
            type="button"
            disabled={busy}
            onClick={() =>
              logout.mutate(undefined, {
                onSettled: () => navigate(`/login?next=${encodeURIComponent(next)}`, { replace: true }),
              })
            }
          >
            {logout.isPending ? 'Logging out…' : 'Switch account'}
          </button>
        </nav>
      }
    >
      <form
        id="tv-form"
        inert={busy}
        onSubmit={onFormSubmit}
        onChange={() => {
          if (failure) setFailure(null)
        }}
        noValidate
      >
        {useLink ? (
          <div className="auth-field" data-invalid={!!codeError || undefined}>
            <div className="auth-label">
              <span id="tv-code-label">TV code</span>
            </div>
            <div
              className="auth-input auth-code"
              data-field="tv-code"
              role="group"
              aria-labelledby="tv-code-label"
              aria-describedby="tv-code-note"
            >
              <Tv size={18} strokeWidth={1.7} aria-hidden />
              <code className="auth-code-value" aria-label={formatted}>
                {halves ? (
                  <>
                    <span>{halves[0]}</span>
                    <i aria-hidden />
                    <span>{halves[1]}</span>
                  </>
                ) : (
                  formatted
                )}
              </code>
            </div>
            <div className="auth-aside">
              <button
                type="button"
                className="auth-link hit-area"
                disabled={busy}
                onClick={() => {
                  setFailure(null)
                  setAttempt(0)
                  setManual(true)
                }}
              >
                Enter another
              </button>
            </div>
            <div id="tv-code-note" className="auth-note" aria-live="polite">
              {codeError ?? 'Make sure this matches your TV screen.'}
            </div>
          </div>
        ) : (
          <AuthField
            label="TV code"
            name="tv-code"
            placeholder="8-character code"
            autoComplete="one-time-code"
            autoCapitalize="characters"
            maxLength={9}
            value={typed}
            onChange={(e) => setTyped(shownCode(e.target.value))}
            hint="Shown on your TV screen."
            error={codeError}
            aside={
              fromLink ? (
                <button
                  type="button"
                  className="auth-link hit-area"
                  disabled={busy}
                  onClick={() => {
                    setFailure(null)
                    setAttempt(0)
                    setManual(false)
                  }}
                >
                  Use QR code
                </button>
              ) : undefined
            }
            autoFocus
          />
        )}
        {needsPassword && (
          <AuthField
            label="Password"
            name="password"
            type="password"
            placeholder="Enter your password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            hint="Unlocks saves on the TV. Stays on this device."
            error={passwordError}
          />
        )}
      </form>
    </AuthScene>
  )
}
