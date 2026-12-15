import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { passwordLogin } from '../auth/passwordLogin'
import { thisDevice } from '../auth/thisDevice'
import { keysAtLogin } from '../keys/useKeys'
import { ApiError } from '../api/client'
import { AuthFrame } from '../components/AuthFrame'
import { Alert, Button, Field, quietLinkClass, textLinkClass } from '../components/ui'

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
  // The button stays live: an empty field is named after a press, not by a grey button.
  const [tried, setTried] = useState(false)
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

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (!email.trim() || !password) return
    login.mutate()
  }

  return (
    <AuthFrame title="Log in">
      <form onSubmit={submit} className="space-y-3" noValidate>
        <Field
          label="Email"
          name="email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={tried && !email.trim() ? 'Enter your email.' : undefined}
          required
          autoFocus
        />
        <Field
          label="Password"
          name="password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={tried && !password ? 'Enter your password.' : undefined}
          required
        />
        <Button type="submit" className="mt-2 w-full" disabled={login.isPending}>
          {login.isPending ? 'Logging in…' : 'Log in'}
        </Button>
        {/* Under the button, so it does not move the fields. */}
        {login.error && <Alert kind="error">{loginErrorText(login.error)}</Alert>}
      </form>
      <p className="mt-4 text-[14px] text-muted">
        <Link to="/forgot-password" className={quietLinkClass}>
          Forgot your password?
        </Link>
      </p>
      <p className="mt-6 text-[14px] text-muted">
        No account yet?{' '}
        <Link to="/register" className={textLinkClass}>
          Create one
        </Link>
      </p>
    </AuthFrame>
  )
}
