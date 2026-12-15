import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { authApi, credentialRules } from '../api/auth'
import { useRegistration } from '../auth/useRegistration'
import { ApiError } from '../api/client'
import { thisDevice } from '../auth/thisDevice'
import { PASSWORD_HINT, passwordError, repeatError, usernameError } from '../lib/credentials'
import { useDebounced } from '../lib/useDebounced'
import { AuthFrame } from '../components/AuthFrame'
import { EmailCodeForm } from '../components/EmailCodeForm'
import { RecoveryDownload } from '../components/RecoveryDownload'
import { loginValue } from '../keys/password'
import { keysAtLogin, makeRecovery } from '../keys/useKeys'
import { StateScreen } from '../components/StateScreen'
import { Alert, Button, ButtonLink, Field, textLinkClass } from '../components/ui'

type Errors = Partial<Record<'email' | 'username' | 'password' | 'repeat' | 'invite', string>>

function validateRegistration(
  email: string,
  username: string,
  password: string,
  repeat: string,
  invite: string,
  inviteRequired: boolean,
): Errors {
  const errors: Errors = {
    invite: inviteRequired && !invite ? 'Ask the owner for an invite code' : undefined,
    email: credentialRules.email.test(email) ? undefined : 'Enter an email address.',
    username: usernameError(username),
    password: passwordError(password, email),
    repeat: repeatError(password, repeat),
  }
  return Object.fromEntries(Object.entries(errors).filter(([, v]) => v)) as Errors
}

export function RegisterPage() {
  const { inviteRequired } = useRegistration()
  // An invite link carries the code: /register?invite=…
  const [params] = useSearchParams()
  const [invite, setInvite] = useState(params.get('invite') ?? '')
  const [email, setEmail] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  // A field is checked half a second after the player stops typing in it, once it is not
  // empty; after a submit every field is checked.
  const [submitted, setSubmitted] = useState(false)
  const typed = useDebounced({ email, username, password, repeat, invite }, 500)
  const found = validateRegistration(
    typed.email.trim(),
    typed.username.trim(),
    typed.password,
    typed.repeat,
    typed.invite.trim(),
    inviteRequired,
  )
  const errors: Errors = submitted
    ? found
    : Object.fromEntries(Object.entries(found).filter(([field]) => typed[field as keyof typeof typed] !== ''))
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  // The password stays in the browser: the server gets a value derived from it.
  const [recovery, setRecovery] = useState<string | null>(null)
  // After the account is made it asks for the emailed code; only then the keys to the
  // saves are made, and the recovery file offered.
  const [confirming, setConfirming] = useState(false)
  const register = useMutation({
    mutationFn: async () => {
      const value = await loginValue(email.trim(), password)
      await authApi.register(email.trim(), username.trim(), value, invite.trim())
      // Logs straight in. If that fails the account still exists, and the success screen
      // sends the player to the login page.
      const session = await authApi.login(email.trim(), value).catch(() => null)
      if (!session) return null
      thisDevice.set(session.sessionId)
      return session
    },
    onSuccess: (session) => {
      if (session) setConfirming(true)
    },
  })
  const afterCode = async () => {
    const user = await authApi.me()
    queryClient.setQueryData(['me'], user)
    // The keys to the saves, and the recovery file to keep.
    await keysAtLogin(user.email, password)
    const code = await makeRecovery(user.email, password).catch(() => null)
    if (code) setRecovery(code)
    else navigate('/library', { replace: true })
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    const found = validateRegistration(email.trim(), username.trim(), password, repeat, invite.trim(), inviteRequired)
    if (Object.keys(found).length === 0) register.mutate()
  }

  const serverError = register.error
  const badInvite = serverError instanceof ApiError && serverError.serviceCode === 'API-015'
  const taken =
    serverError instanceof ApiError && serverError.status === 409
      ? serverError.serviceCode === 'API-002'
        ? 'This username is taken. Choose another one.'
        : 'An account with this email already exists.'
      : null

  if (register.isSuccess && !register.data) {
    return (
      <main className="h-dvh bg-ground">
        <StateScreen
          kind="success"
          title="Success!"
          text="Your account has been created."
          action={
            <ButtonLink to="/login" replace>
              Continue
            </ButtonLink>
          }
        />
      </main>
    )
  }

  if (confirming && !recovery) {
    return (
      <AuthFrame title="Confirm your email">
        <EmailCodeForm email={email.trim()} onVerified={afterCode} />
      </AuthFrame>
    )
  }

  return recovery ? (
    <AuthFrame title="Save your recovery file">
      <RecoveryDownload email={email.trim()} code={recovery} onDone={() => navigate('/library', { replace: true })} />
    </AuthFrame>
  ) : (
    <AuthFrame title="Create an account">
      <form onSubmit={submit} className="space-y-3" noValidate>
        {inviteRequired && (
          <Field
            label="Invite code"
            name="invite"
            autoComplete="off"
            value={invite}
            onChange={(e) => setInvite(e.target.value)}
            error={errors.invite}
            hint="PixelCloud is for invited friends only."
          />
        )}
        <Field
          label="Email"
          name="email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={errors.email}
          autoFocus
        />
        <Field
          label="Username"
          name="username"
          autoComplete="username"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={errors.username}
          hint="Shown to the other players."
        />
        <Field
          label="Password"
          name="password"
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={errors.password}
          hint={PASSWORD_HINT}
        />
        <Field
          label="Repeat password"
          name="repeat-password"
          type="password"
          autoComplete="new-password"
          value={repeat}
          onChange={(e) => setRepeat(e.target.value)}
          error={errors.repeat}
        />
        <Button type="submit" className="mt-2 w-full" disabled={register.isPending}>
          {register.isPending ? 'Creating…' : 'Create account'}
        </Button>
        {/* Under the button, so it does not move the fields. */}
        {serverError && (
          <Alert kind="error">
            {taken ??
              (badInvite
                ? 'This invite code is unknown, expired or already used.'
                : serverError instanceof ApiError && serverError.status === 400
                  ? 'Check the fields above.'
                  : 'Could not reach PixelCloud. Check the connection and try again.')}
          </Alert>
        )}
      </form>
      <p className="mt-6 text-[14px] text-muted">
        Already have one?{' '}
        <Link to="/login" className={textLinkClass}>
          Log in
        </Link>
      </p>
    </AuthFrame>
  )
}
