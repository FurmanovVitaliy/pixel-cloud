import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LockKeyhole, MonitorSmartphone, KeyRound } from 'lucide-react'
import { useRef, useState, type FormEvent } from 'react'
import { changePassword, makeRecovery, usePlayerKeys } from '@/entities/keys'
import type { useLogout } from '@/features/auth'
import { OpenSaves, RecoveryDownload } from '@/features/saves'
import { AHEAD_MS } from '@/shared/api/cache'
import { ApiError } from '@/shared/api/client'
import { sessionsQuery } from '@/shared/api/queries'
import { PASSWORD_HINT, passwordError, repeatError } from '@/shared/lib/credentials'
import { shake } from '@/shared/lib/shake'
import { useDebounced } from '@/shared/lib/useDebounced'
import { Alert } from '@/shared/ui'
import { AuthAction, AuthField } from '@/widgets/auth-scene'
import { AccountRow } from './AccountPanel'
import { SessionsSection } from './SessionsSection'

export function Security({ email, logout }: { email: string; logout: ReturnType<typeof useLogout> }) {
  const keys = usePlayerKeys(email)
  const sessions = useQuery({ ...sessionsQuery, staleTime: AHEAD_MS })
  const count = sessions.data?.filter((s) => s.status === 'SESSION_ACTIVE').length
  const recovery = keys.state?.devices.some((d) => d.kind === 'recovery')
  // Keep the one-time file available when the player puts the panel away before downloading.
  const [code, setCode] = useState('')
  const locked = keys.status === 'locked' || keys.status === 'changed'
  const unavailable = locked ? (
    <OpenSaves account={email} />
  ) : keys.status !== 'open' ? (
    <p>
      {keys.status === 'loading' ? 'Checking saves…' : keys.error || 'Log in again on this device to open your saves.'}
    </p>
  ) : null
  return (
    <section>
      <h2>Security &amp; saves</h2>
      <div className="account-list">
        <AccountRow
          icon={MonitorSmartphone}
          label="Active sessions"
          value={count === undefined ? undefined : count === 1 ? '1 device' : count + ' devices'}
        >
          <SessionsSection logout={logout} sessions={sessions} />
        </AccountRow>
        <AccountRow icon={LockKeyhole} label="Password & encrypted saves" value={locked ? 'Locked' : null}>
          {unavailable ?? <PasswordForm email={email} />}
        </AccountRow>
        <AccountRow icon={KeyRound} label="Recovery file" value={code ? 'Download' : recovery ? 'Created' : undefined}>
          {code ? (
            <RecoveryDownload email={email} code={code} onDone={() => setCode('')} />
          ) : (
            (unavailable ?? <PasswordForm email={email} onMade={setCode} replace={recovery} />)
          )}
        </AccountRow>
      </div>
    </section>
  )
}

function PasswordForm({
  email,
  onMade,
  replace,
}: {
  email: string
  onMade?: (code: string) => void
  replace?: boolean
}) {
  const [old, setOld] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const [tried, setTried] = useState(false)
  const form = useRef<HTMLFormElement>(null)
  const typed = { next: useDebounced(next, 500), repeat: useDebounced(repeat, 500) }
  const shown = tried ? { next, repeat } : typed
  const reject = (name: string) => {
    const input = form.current?.elements.namedItem(name)
    if (input instanceof HTMLInputElement) {
      input.focus()
      input.select()
      shake(input.closest('.auth-input'), 6)
    }
  }
  const queryClient = useQueryClient()
  const action = useMutation({
    mutationFn: async () => {
      if (onMade) onMade(await makeRecovery(email, old))
      else await changePassword(email, old, next)
    },
    onSuccess: () => {
      // A new password logs the other devices out.
      if (!onMade) void queryClient.invalidateQueries(sessionsQuery)
      setOld('')
      setNext('')
      setRepeat('')
      setTried(false)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 401) reject('current-password')
    },
  })
  const wrong = action.error instanceof ApiError && action.error.status === 401
  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (action.isPending) return
    setTried(true)
    if (!old) return reject('current-password')
    if (!onMade && passwordError(next, email)) return reject('new-password')
    if (!onMade && repeatError(next, repeat)) return reject('repeat-password')
    action.mutate()
  }
  return (
    <>
      <p>
        {onMade
          ? 'Keep the file somewhere private. You’ll need it to recover your saves if you forget your password.'
          : 'Your password also protects your saved games.'}
        {replace && ' A new file will replace your old one.'}
      </p>
      <form
        id="account-password"
        ref={form}
        onSubmit={submit}
        noValidate
        className="mt-5"
        onChange={() => {
          if (!action.isPending) action.reset()
        }}
      >
        <AuthField
          name="current-password"
          label="Current password"
          type="password"
          autoComplete="current-password"
          value={old}
          onChange={(e) => setOld(e.target.value)}
          readOnly={action.isPending}
          error={wrong ? 'The password is wrong.' : tried && !old ? 'Enter your current password.' : undefined}
        />
        {!onMade && (
          <>
            <AuthField
              name="new-password"
              label="New password"
              type="password"
              autoComplete="new-password"
              value={next}
              onChange={(e) => setNext(e.target.value)}
              readOnly={action.isPending}
              hint={PASSWORD_HINT}
              error={(shown.next && next) || tried ? passwordError(shown.next, email) : undefined}
            />
            <AuthField
              name="repeat-password"
              label="Repeat password"
              type="password"
              autoComplete="new-password"
              value={repeat}
              onChange={(e) => setRepeat(e.target.value)}
              readOnly={action.isPending}
              error={(shown.repeat && repeat) || tried ? repeatError(shown.next, shown.repeat) : undefined}
            />
          </>
        )}
        <AuthAction
          form="account-password"
          busy={action.isPending}
          label={onMade ? (replace ? 'Replace recovery file' : 'Create recovery file') : 'Change password'}
          busyLabel={onMade ? 'Creating file…' : 'Changing password…'}
        />
        <div className="mt-3 empty:hidden">
          {action.error && !wrong && <Alert kind="error">{action.error.message}</Alert>}
          {action.isSuccess && !onMade && (
            <Alert kind="success">Password changed. Use the new password on your other devices.</Alert>
          )}
        </div>
      </form>
    </>
  )
}
