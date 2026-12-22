import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { passwordLogin } from '@/features/auth'
import { thisDevice } from '@/shared/lib/thisDevice'
import { keysAtLogin } from '@/entities/keys'
import { ApiError } from '@/shared/api/client'
import { AuthAction, AuthScene, AuthSwitch } from '@/widgets/auth-scene'
import { Field } from '@/shared/ui'

// safeNext keeps the redirect after login inside the portal: "//host" and "/\\host" are
// other sites to the browser.
function safeNext(next: string | null): string {
  if (!next || !next.startsWith('/') || next.startsWith('//') || next.startsWith('/\\')) return '/library'
  try {
    const url = new URL(next, window.location.origin)
    return url.origin === window.location.origin ? url.pathname + url.search + url.hash : '/library'
  } catch {
    return '/library'
  }
}

function loginErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 401 || err.status === 404) return 'The email or password is wrong.'
    if (err.status === 403) return 'This account is blocked. Ask the owner of PixelCloud.'
    if (err.status === 400) return 'Check the email and the password.'
  }
  return 'Could not reach PixelCloud. Check the connection and try again.'
}

export function LoginPage() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  // The button stays live: an empty field is named after a press, not by a grey button. Each press
  // counts, so a field still empty shakes again.
  const [tried, setTried] = useState(0)
  const passwordField = useRef<HTMLInputElement>(null)
  // The server said no to this email and password: both fields stand in the error state until one of
  // them is changed.
  const [refused, setRefused] = useState(false)
  const login = useMutation({
    mutationFn: () => passwordLogin(email.trim(), password),
    onSuccess: (res) => {
      queryClient.setQueryData(['me'], res.user)
      // The login's answer names the player but not their linked Steam account: /auth/me does,
      // asked again at once rather than after the minute the answer counts as fresh.
      void queryClient.invalidateQueries({ queryKey: ['me'] })
      thisDevice.set(res.sessionId)
      // The password opens the player's saves here, out of their sight.
      keysAtLogin(res.user.email, password)
      navigate(safeNext(params.get('next')), { replace: true })
    },
    // A wrong password: back in its field, the typed one selected, so the next try is just typing.
    onError: (err) => {
      if (!(err instanceof ApiError && (err.status === 401 || err.status === 404))) return
      setRefused(true)
      passwordField.current?.select()
    },
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried((n) => n + 1)
    if (!email.trim() || !password) return
    // The answer decides again: no shake of the fields now and of the form again on the answer.
    setRefused(false)
    login.mutate()
  }

  return (
    <AuthScene
      nav={<AuthSwitch />}
      title="Welcome back"
      alert={login.error ? loginErrorText(login.error) : null}
      alertKey={login.submittedAt}
      actions={<AuthAction form="login-form" busy={login.isPending} label="Log in" busyLabel="Logging in" />}
    >
      <form id="login-form" onSubmit={submit} noValidate>
        <Field
          inset
          label="Email"
          name="email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
            setRefused(false)
          }}
          error={tried && !email.trim() ? 'Enter your email.' : refused ? 'Is this the right email?' : undefined}
          attempt={tried}
          required
          autoFocus
        />
        <div className="mt-2">
          <Field
            inset
            label="Password"
            name="password"
            type="password"
            ref={passwordField}
            autoComplete="current-password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value)
              setRefused(false)
            }}
            error={tried && !password ? 'Enter your password.' : refused ? 'Check the password.' : undefined}
            attempt={tried}
            aside={
              <Link to="/forgot-password" className={quiet}>
                Forgot password?
              </Link>
            }
            required
          />
        </div>
      </form>
    </AuthScene>
  )
}

// A small link in a field's note line: a finger gets a target around it (hit-area).
const quiet =
  'hit-area shrink-0 font-semibold text-muted transition-colors duration-(--dur-2) ease-out-expo hover:text-ink active:text-ink'
