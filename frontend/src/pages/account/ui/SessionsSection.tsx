import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LogOut, Monitor, Smartphone, Tablet, Tv } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { keysActions } from '@/entities/keys'
import type { useLogout } from '@/features/auth'
import { authApi } from '@/shared/api/auth'
import { AHEAD_MS } from '@/shared/api/cache'
import type { AuthSession } from '@/shared/api/types'
import { thisDevice } from '@/shared/lib/thisDevice'
import { when } from '@/shared/lib/when'
import { Alert, Button } from '@/shared/ui'
import { SessionsBar } from './SessionsBar'

// How many sessions the list shows before "Show more": this device and the latest others.
const SESSIONS_SHOWN = 3

// The device names auth gives are "<browser> on <OS>", or "PixelCloud TV app".
function DeviceIcon({ device }: { device: string }) {
  const props = { className: 'size-[18px]', 'aria-hidden': true }
  if (/tv app/i.test(device)) return <Tv {...props} />
  if (/ipad/i.test(device)) return <Tablet {...props} />
  if (/ios|iphone|android/i.test(device)) return <Smartphone {...props} />
  return <Monitor {...props} />
}

// SessionsSection lists where the player is logged in and ends the sessions they do not
// recognise. Ending every session ends this one too: the page's own logout takes the player out.
export function SessionsSection({ logout }: { logout: ReturnType<typeof useLogout> }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [allSessions, setAllSessions] = useState(false)
  const sessions = useQuery({
    queryKey: ['sessions'],
    queryFn: authApi.sessions,
    staleTime: AHEAD_MS,
  })
  // Ending a session takes out the key that browser keeps to the player's saves too, where this
  // tab can; the password still opens them there at the next login.
  const revoke = useMutation({
    mutationFn: async (sessionId: string) => {
      await keysActions.forget(sessionId)
      await authApi.revokeSession(sessionId)
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['sessions'] }),
  })
  const revokeAll = useMutation({
    mutationFn: authApi.revokeAllSessions,
    // Every session ends, this one included.
    onSuccess: () => logout.mutate(undefined, { onSettled: () => navigate('/login') }),
  })

  const current = thisDevice.get()
  // This device first, then the most recent; the rest wait behind "Show more".
  const active = (sessions.data ?? [])
    .filter((s) => s.status === 'SESSION_ACTIVE')
    .sort(
      (x, y) =>
        Number(y.sessionId === current) - Number(x.sessionId === current) ||
        y.lastActivity.localeCompare(x.lastActivity),
    )
  const row = (s: AuthSession) => (
    <SessionRow
      key={s.sessionId}
      session={s}
      current={s.sessionId === current}
      busy={revoke.isPending && revoke.variables === s.sessionId}
      onRevoke={() => revoke.mutate(s.sessionId)}
    />
  )

  return (
    <section className="flex min-w-0 flex-col max-lg:order-3 max-lg:border-t max-lg:border-line max-lg:pt-8">
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Where you are logged in</h2>
      <p className="mt-1 text-[14px] text-muted">End a session you do not recognise.</p>

      <div className="mt-5">
        {sessions.isPending ? (
          // Rows of the list's own height in place of the sessions while they come, as many as
          // it shows before "Show more", so the sections under it stay where they are.
          <ul role="status" aria-label="Loading sessions">
            {Array.from({ length: SESSIONS_SHOWN }, (_, i) => (
              <li key={i} className="grid h-[76px] grid-cols-[auto_1fr] items-center gap-x-4">
                <span className="skeleton size-10 rounded-[10px]" />
                <span className="flex flex-col gap-2">
                  <span className="skeleton h-3.5 w-36 rounded-full" />
                  <span className="skeleton h-3 w-56 max-w-full rounded-full" />
                </span>
              </li>
            ))}
          </ul>
        ) : sessions.isError ? (
          <Alert kind="error">The session list did not load.</Alert>
        ) : (
          <>
            <ul>{active.slice(0, SESSIONS_SHOWN).map(row)}</ul>
            {/* The rest unfold under them and fold back; folded, the pad passes them by. */}
            {active.length > SESSIONS_SHOWN && (
              <div
                inert={!allSessions}
                className={`grid transition-[grid-template-rows,opacity] duration-(--dur-4) ease-out-expo motion-reduce:transition-none ${
                  allSessions ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0'
                }`}
              >
                <ul className="min-h-0 overflow-hidden">{active.slice(SESSIONS_SHOWN).map(row)}</ul>
              </div>
            )}
          </>
        )}
        {revoke.isError && (
          <div className="mt-4">
            <Alert kind="error">The session was not ended. Try again.</Alert>
          </div>
        )}
        <SessionsBar
          more={active.length > SESSIONS_SHOWN ? active.length - SESSIONS_SHOWN : 0}
          expanded={allSessions}
          onMore={() => setAllSessions((v) => !v)}
          everywhere={active.length > 1}
          busy={revokeAll.isPending}
          onEverywhere={() => revokeAll.mutate()}
        />
      </div>
    </section>
  )
}

function SessionRow({
  session,
  current,
  busy,
  onRevoke,
}: {
  session: AuthSession
  current: boolean
  busy: boolean
  onRevoke: () => void
}) {
  return (
    // On a phone the button keeps only its icon, so the device and the time keep the width.
    <li className="grid grid-cols-[auto_1fr_auto] items-center gap-x-4 py-4">
      <span
        className={`grid size-10 shrink-0 place-items-center rounded-[10px] ${current ? 'bg-ember/12 text-ember' : 'bg-raised text-muted'}`}
      >
        <DeviceIcon device={session.device} />
      </span>
      <div className="min-w-0 flex-1">
        <p className="font-sans flex flex-wrap items-center gap-x-2 gap-y-1 text-[15px] font-semibold [overflow-wrap:anywhere]">
          {session.device || 'Unknown device'}
          {current && (
            <span className="inline-flex h-5 items-center rounded-full bg-ember/12 px-2 text-[12px] font-bold tracking-[0.04em] text-ember uppercase">
              This device
            </span>
          )}
        </p>
        <p className="tabular mt-0.5 text-[13px] text-muted">
          {session.country ? `${session.country} · ` : ''}last active {when(session.lastActivity)}
        </p>
      </div>
      {!current && (
        <Button
          variant="quiet"
          disabled={busy}
          onClick={onRevoke}
          aria-label={busy ? 'Ending…' : 'End session'}
          title="End session"
          className="text-danger/85! hover:text-danger! max-sm:w-11 max-sm:px-0"
        >
          <LogOut className="size-4 sm:hidden" aria-hidden />
          <span className="max-sm:hidden">{busy ? 'Ending…' : 'End session'}</span>
        </Button>
      )}
    </li>
  )
}
