import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { authApi, credentialRules } from '@/shared/api/auth'
import { useRegistration } from '@/features/auth'
import { ApiError } from '@/shared/api/client'
import { thisDevice } from '@/shared/lib/thisDevice'
import { PASSWORD_HINT, passwordError, repeatError, usernameError } from '@/shared/lib/credentials'
import { useDebounced } from '@/shared/lib/useDebounced'
import { AuthAction, AuthField, AuthScene, AuthSwitch, PasswordPair } from '@/widgets/auth-scene'
import { RecoveryDownload } from '@/features/saves'
import { loginValue, keysAtLogin, makeRecovery } from '@/entities/keys'
import { ButtonLink } from '@/shared/ui'
import { ConfirmEmail } from './ConfirmEmail'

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
  const [submitted, setSubmitted] = useState(0)
  const values = useMemo(
    () => ({ email, username, password, repeat, invite }),
    [email, username, password, repeat, invite],
  )
  const typed = useDebounced(values, 500)
  const found = validateRegistration(email.trim(), username.trim(), password, repeat, invite.trim(), inviteRequired)
  const errors: Errors = submitted
    ? { ...found }
    : Object.fromEntries(
        Object.entries(found).filter(([field]) => {
          const name = field as keyof Errors
          return values[name] && values[name] === typed[name]
        }),
      )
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
    setSubmitted((n) => n + 1)
    if (register.isPending) return
    if (Object.keys(found).length === 0) register.mutate()
  }

  const serverError = register.error
  const badInvite = serverError instanceof ApiError && serverError.serviceCode === 'API-015'
  const taken = serverError instanceof ApiError && serverError.status === 409
  const rejected = badInvite
    ? 'invite'
    : taken
      ? serverError.serviceCode === 'API-002'
        ? 'username'
        : 'email'
      : undefined
  if (rejected === 'invite') errors.invite = 'This invite code is invalid or expired.'
  if (rejected === 'username') errors.username = 'This username is taken. Choose another one.'
  if (rejected === 'email') errors.email = 'An account with this email already exists.'

  if (register.isSuccess && !register.data) {
    return (
      <AuthScene title="Account created" status="Log in to confirm your email and start playing.">
        <ButtonLink to="/login" replace>
          Log in
        </ButtonLink>
      </AuthScene>
    )
  }

  const alert =
    !serverError || rejected
      ? null
      : serverError instanceof ApiError && serverError.status === 400
        ? 'Check your account details.'
        : 'Connection failed. Please try again.'

  if (confirming && !recovery) {
    return <ConfirmEmail email={email.trim()} onVerified={afterCode} />
  }

  return recovery ? (
    <AuthScene title="Save your recovery file">
      <RecoveryDownload email={email.trim()} code={recovery} onDone={() => navigate('/library', { replace: true })} />
    </AuthScene>
  ) : (
    <AuthScene
      attempt={submitted}
      nav={<AuthSwitch />}
      title="Create account"
      alert={alert}
      rejected={rejected}
      alertKey={register.submittedAt}
      actions={
        <AuthAction form="register-form" busy={register.isPending} label="Create account" busyLabel="Creating" />
      }
    >
      <form
        inert={register.isPending}
        id="register-form"
        onSubmit={submit}
        onChange={() => {
          if (register.isError) register.reset()
        }}
        noValidate
      >
        {inviteRequired && (
          <AuthField
            label="Invite code"
            name="invite"
            placeholder="Enter your invite code"
            autoFocus={!invite}
            autoComplete="off"
            value={invite}
            onChange={(e) => setInvite(e.target.value)}
            error={errors.invite}
          />
        )}
        <AuthField
          label="Email"
          name="email"
          type="email"
          placeholder="you@example.com"
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={errors.email}
          autoFocus={!inviteRequired || !!invite}
        />
        <AuthField
          label="Username"
          name="username"
          placeholder="Choose a username"
          autoComplete="username"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={errors.username}
        />
        <PasswordPair
          password={password}
          repeat={repeat}
          onPassword={setPassword}
          onRepeat={setRepeat}
          passwordError={errors.password}
          repeatError={errors.repeat}
          hint={PASSWORD_HINT}
        />
      </form>
    </AuthScene>
  )
}
