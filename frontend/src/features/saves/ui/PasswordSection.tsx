import { useState, type FormEvent } from 'react'
import { ApiError } from '@/shared/api/client'
import { changePassword, makeRecovery, usePlayerKeys } from '@/entities/keys'
import { PASSWORD_HINT, passwordError, repeatError } from '@/shared/lib/credentials'
import { useDebounced } from '@/shared/lib/useDebounced'
import { RecoveryDownload } from './RecoveryDownload'
import { Alert, Button, Field } from '@/shared/ui'

// The password and the recovery file: the password locks the saves, so changing it
// changes their lock too, and an account made before the recovery file gets one here.

const failure = (err: unknown) =>
  err instanceof ApiError && err.status === 401
    ? 'The password is wrong.'
    : err instanceof Error
      ? err.message
      : String(err)

export function PasswordSection({ email, className = '' }: { email: string; className?: string }) {
  const keys = usePlayerKeys(email)
  const hasRecovery = !!keys.state?.devices.some((d) => d.kind === 'recovery')
  // The file to download stays here, not in the form: making it reads the keys again, and the
  // form changes with them.
  const [code, setCode] = useState<string | null>(null)

  return (
    <section className={`shrink-0 ${className}`}>
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Password</h2>
      <p className="mt-1 text-[14px] text-muted">Your password also locks your saves: nobody else can read them.</p>
      <ChangePassword email={email} disabled={keys.status !== 'open'} />
      {code ? (
        <div className="mt-8">
          <RecoveryDownload email={email} code={code} onDone={() => setCode(null)} />
        </div>
      ) : (
        keys.status === 'open' && <MakeRecovery email={email} hasRecovery={hasRecovery} onMade={setCode} />
      )}
    </section>
  )
}

function ChangePassword({ email, disabled }: { email: string; disabled: boolean }) {
  const [old, setOld] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const [state, setState] = useState<{ busy?: boolean; error?: string; done?: boolean }>({})
  // A field is checked half a second after the player stops typing in it, as on registration:
  // a message changing at every key reads as the form shaking.
  const [tried, setTried] = useState(false)
  const typed = useDebounced({ next, repeat }, 500)
  const shown = tried ? { next, repeat } : typed
  const errors = {
    next: shown.next || tried ? passwordError(shown.next, email) : undefined,
    repeat: shown.repeat || tried ? repeatError(shown.next, shown.repeat) : undefined,
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (passwordError(next, email) || repeatError(next, repeat)) return
    setState({ busy: true })
    changePassword(email, old, next).then(
      () => {
        setOld('')
        setNext('')
        setRepeat('')
        setTried(false)
        setState({ done: true })
      },
      (err: unknown) => setState({ error: failure(err) }),
    )
  }

  return (
    <form onSubmit={submit} className="mt-6 grid gap-3 sm:grid-cols-3">
      <Field
        compact
        label="Current password"
        name="current-password"
        type="password"
        autoComplete="current-password"
        value={old}
        onChange={(e) => setOld(e.target.value)}
      />
      <Field
        compact
        label="New password"
        name="new-password"
        type="password"
        autoComplete="new-password"
        value={next}
        onChange={(e) => setNext(e.target.value)}
        error={errors.next}
      />
      <Field
        compact
        label="Repeat it"
        name="repeat-password"
        type="password"
        autoComplete="new-password"
        value={repeat}
        onChange={(e) => setRepeat(e.target.value)}
        error={errors.repeat}
      />
      {/* The rule under all three fields, in their message line, while no field has an error:
          under one field it was cut off. */}
      {!errors.next && !errors.repeat && (
        <p className="text-[13px] leading-[18px] text-muted sm:col-span-3 sm:-mt-[30px]">{PASSWORD_HINT}</p>
      )}
      <div className="flex flex-col items-start gap-3 sm:col-span-3">
        <Button
          type="submit"
          variant="outline"
          className="tap-44 h-9! self-end"
          disabled={disabled || state.busy || !old || !next || !repeat}
        >
          {state.busy ? 'Changing…' : 'Change password'}
        </Button>
        {disabled && <p className="text-[13px] text-muted">Log in again on this device to change the password.</p>}
        {state.error && <Alert kind="error">{state.error}</Alert>}
        {state.done && (
          <Alert kind="success">The password is changed. Your other devices log in with it from now on.</Alert>
        )}
      </div>
    </form>
  )
}

function MakeRecovery({
  email,
  hasRecovery,
  onMade,
}: {
  email: string
  hasRecovery: boolean
  onMade: (code: string) => void
}) {
  const [password, setPassword] = useState('')
  const [state, setState] = useState<{ busy?: boolean; error?: string }>({})

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setState({ busy: true })
    makeRecovery(email, password).then(
      (made) => {
        setPassword('')
        setState({})
        onMade(made)
      },
      (err: unknown) => setState({ error: failure(err) }),
    )
  }

  return (
    <form onSubmit={submit} className="mt-8 flex flex-col items-start gap-3">
      <p className="font-sans text-[15px] font-semibold text-ink">
        {hasRecovery ? 'Recovery file' : 'You have no recovery file'}
      </p>
      <p className="text-[14px] text-muted">
        If you lose your password, only a recovery file brings your saves back.
        {hasRecovery ? ' Lost yours? Make a new one: the old one stops working.' : ''}
      </p>
      <div className="flex w-full flex-wrap items-end justify-end gap-3">
        <div className="min-w-[min(100%,240px)] flex-1">
          <Field
            compact
            label="Your password"
            name="recovery-password"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </div>
        <Button
          type="submit"
          variant="outline"
          className="tap-44 h-9! mb-6 shrink-0"
          disabled={state.busy || !password}
        >
          {state.busy ? 'Making…' : hasRecovery ? 'Make a new recovery file' : 'Make a recovery file'}
        </Button>
      </div>
      {state.error && <Alert kind="error">{state.error}</Alert>}
    </form>
  )
}
