import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { passwordLogin } from '@/features/auth'
import { thisDevice } from '@/shared/lib/thisDevice'
import { keysAtLogin } from '@/entities/keys'
import { credentialRules } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import { AuthAction, AuthField, AuthScene, AuthSwitch } from '@/widgets/auth-scene'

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
  })
  const refused = login.error instanceof ApiError && (login.error.status === 401 || login.error.status === 404)
  const emailError = !email.trim()
    ? 'Enter your email.'
    : !credentialRules.email.test(email.trim())
      ? 'Enter a valid email address.'
      : undefined

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried((n) => n + 1)
    if (emailError || !password || login.isPending) return
    login.mutate()
  }

  return (
    <AuthScene
      attempt={tried}
      nav={<AuthSwitch />}
      title="Welcome back"
      rejected={refused ? 'password' : undefined}
      alert={login.error && !refused ? loginErrorText(login.error) : null}
      alertKey={login.submittedAt}
      actions={<AuthAction form="login-form" busy={login.isPending} label="Log in" busyLabel="Logging in" />}
    >
      <form
        id="login-form"
        inert={login.isPending}
        onSubmit={submit}
        onChange={() => {
          if (login.isError) login.reset()
        }}
        noValidate
      >
        <AuthField
          label="Email"
          name="email"
          type="email"
          placeholder="you@example.com"
          autoComplete="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
          }}
          error={tried ? emailError : undefined}
          aria-invalid={refused || !!(tried && emailError)}
          autoFocus
        />

        <AuthField
          label="Password"
          name="password"
          type="password"
          placeholder="Enter your password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => {
            setPassword(e.target.value)
          }}
          error={refused ? loginErrorText(login.error) : tried && !password ? 'Enter your password.' : undefined}
          aside={
            <Link to="/forgot-password" state={{ email: email.trim() }} className="auth-link hit-area">
              Forgot password?
            </Link>
          }
        />
      </form>
    </AuthScene>
  )
}
