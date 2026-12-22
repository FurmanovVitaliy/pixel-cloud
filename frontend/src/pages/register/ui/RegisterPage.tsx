import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { authApi, credentialRules } from '@/shared/api/auth'
import { useRegistration, EmailCodeForm } from '@/features/auth'
import { ApiError } from '@/shared/api/client'
import { thisDevice } from '@/shared/lib/thisDevice'
import { PASSWORD_HINT, passwordError, repeatError, usernameError } from '@/shared/lib/credentials'
import { useDebounced } from '@/shared/lib/useDebounced'
import { AuthAction, AuthScene, AuthSwitch, PasswordPair } from '@/widgets/auth-scene'
import { RecoveryDownload } from '@/features/saves'
import { loginValue, keysAtLogin, makeRecovery } from '@/entities/keys'
import { StateScreen } from '@/shared/ui/StateScreen'
import { ButtonLink, Field } from '@/shared/ui'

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
  // Counts the submits: a field still in error shakes on each.
  const [submitted, setSubmitted] = useState(0)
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
    setSubmitted((n) => n + 1)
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

  const alert = !serverError
    ? null
    : (taken ??
      (badInvite
        ? 'This invite code is unknown, expired or already used.'
        : serverError instanceof ApiError && serverError.status === 400
          ? 'Check the fields below.'
          : 'Could not reach PixelCloud. Check the connection and try again.'))

  if (confirming && !recovery) {
    return (
      <AuthScene title="Confirm your email">
        <EmailCodeForm email={email.trim()} onVerified={afterCode} />
      </AuthScene>
    )
  }

  return recovery ? (
    <AuthScene title="Save your recovery file">
      <RecoveryDownload email={email.trim()} code={recovery} onDone={() => navigate('/library', { replace: true })} />
    </AuthScene>
  ) : (
    <AuthScene
      nav={<AuthSwitch />}
      title="Create an account"
      alert={alert}
      alertKey={register.submittedAt}
      actions={
        <AuthAction form="register-form" busy={register.isPending} label="Create account" busyLabel="Creating" />
      }
    >
      <form
        id="register-form"
        onSubmit={submit}
        noValidate
        className="grid grid-cols-1 gap-x-3 gap-y-2 roomy:grid-cols-2 short:grid-cols-2"
      >
        {inviteRequired && (
          <div className="col-span-full">
            <Field
              inset
              label="Invite code"
              name="invite"
              autoComplete="off"
              value={invite}
              onChange={(e) => setInvite(e.target.value)}
              error={errors.invite}
              hint="From the friend who invited you."
              attempt={submitted}
            />
          </div>
        )}
        <Field
          inset
          label="Email"
          name="email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={errors.email}
          attempt={submitted}
          autoFocus
        />
        <Field
          inset
          label="Username"
          name="username"
          autoComplete="username"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={errors.username}
          hint="Shown to the other players."
          attempt={submitted}
        />
        <PasswordPair
          password={password}
          repeat={repeat}
          onPassword={setPassword}
          onRepeat={setRepeat}
          passwordError={errors.password}
          repeatError={errors.repeat}
          hint={PASSWORD_HINT}
          attempt={submitted}
        />
      </form>
    </AuthScene>
  )
}
