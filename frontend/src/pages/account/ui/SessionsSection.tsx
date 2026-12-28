import { useQuery } from '@tanstack/react-query'
import { ChevronRight, Monitor, Smartphone, Tablet, Tv } from 'lucide-react'
import { useRef, useState } from 'react'
import { ago } from '@/entities/game'
import type { useLogout } from '@/features/auth'
import { AHEAD_MS } from '@/shared/api/cache'
import { sessionsQuery } from '@/shared/api/queries'
import type { AuthSession } from '@/shared/api/types'
import { thisDevice } from '@/shared/lib/thisDevice'
import { when } from '@/shared/lib/when'
import { Button } from '@/shared/ui'
import { buttonBase } from '@/shared/ui/classes'
import { AccountPanel } from './AccountPanel'
import { SessionConfirmation } from './SessionConfirmation'

const SESSIONS_SHOWN = 3
const endClass = `${buttonBase} px-3 text-muted hover:bg-raised hover:text-danger`

// The device names auth gives are "<browser> on <OS>", or "PixelCloud TV app".
function DeviceIcon({ device }: { device: string }) {
  const props = { size: 18, 'aria-hidden': true }
  if (/tv app/i.test(device)) return <Tv {...props} />
  if (/ipad/i.test(device)) return <Tablet {...props} />
  if (/ios|iphone|android/i.test(device)) return <Smartphone {...props} />
  return <Monitor {...props} />
}

type Logout = ReturnType<typeof useLogout>

export function SessionsSection({ logout }: { logout: Logout }) {
  const sessions = useQuery({ ...sessionsQuery, staleTime: AHEAD_MS })
  const current = thisDevice.get()
  const active = (sessions.data ?? [])
    .filter((s) => s.status === 'SESSION_ACTIVE')
    .sort(
      (x, y) =>
        Number(y.sessionId === current) - Number(x.sessionId === current) ||
        y.lastActivity.localeCompare(x.lastActivity),
    )
  const list = { active, current, logout }
  return (
    <section className="account-sessions">
      <div className="account-head">
        <h2>
          Active sessions{' '}
          {sessions.isSuccess && <span className="ml-1 text-[15px] font-medium text-muted">{active.length}</span>}
        </h2>
        {active.length > 1 && (
          <AccountPanel
            className={`${buttonBase} -my-1.5 gap-1! px-1 text-muted hover:text-ink`}
            title="Active sessions"
            label="View all active sessions"
            trigger={
              <>
                View all <ChevronRight size={16} aria-hidden />
              </>
            }
          >
            {(close) => <AllSessions {...list} close={close} />}
          </AccountPanel>
        )}
      </div>
      {sessions.isPending ? (
        <div className="skeleton h-16 rounded-xl" role="status" aria-label="Loading sessions" />
      ) : sessions.isError ? (
        <button className="account-row" onClick={() => void sessions.refetch()}>
          Sessions unavailable. Try again
        </button>
      ) : !active.length ? (
        <p className="text-muted">No active sessions.</p>
      ) : (
        <ul className="account-list">
          {active.slice(0, SESSIONS_SHOWN).map((s) => (
            <SessionRow key={s.sessionId} session={s} current={s.sessionId === current}>
              <AccountPanel
                title="End session?"
                label={'End session on ' + (s.device || 'Unknown device')}
                trigger="End"
                className={endClass}
              >
                {(close) => <SessionConfirmation target={s} logout={logout} cancel={close} done={close} />}
              </AccountPanel>
            </SessionRow>
          ))}
        </ul>
      )}
    </section>
  )
}

function AllSessions({
  active,
  current,
  logout,
  close,
}: {
  active: AuthSession[]
  current: string | null
  logout: Logout
  close: () => void
}) {
  const [target, setTarget] = useState<AuthSession | 'everywhere'>()
  const opener = useRef<HTMLButtonElement | null>(null)
  function ask(button: HTMLButtonElement, next: AuthSession | 'everywhere') {
    opener.current = button
    setTarget(next)
  }
  return (
    <>
      <div hidden={!!target}>
        <ul>
          {active.map((s) => (
            <SessionRow key={s.sessionId} session={s} current={s.sessionId === current} precise>
              <button
                className={endClass}
                aria-label={'End session on ' + (s.device || 'Unknown device')}
                onClick={(e) => ask(e.currentTarget, s)}
              >
                End
              </button>
            </SessionRow>
          ))}
        </ul>
        <Button variant="quiet" className="mt-4 text-danger!" onClick={(e) => ask(e.currentTarget, 'everywhere')}>
          Log out everywhere
        </Button>
      </div>
      {target && (
        <SessionConfirmation
          target={target}
          logout={logout}
          done={close}
          cancel={() => {
            setTarget(undefined)
            requestAnimationFrame(() => opener.current?.focus())
          }}
        />
      )}
    </>
  )
}

function SessionRow({
  session,
  current,
  precise,
  children,
}: {
  session: AuthSession
  current: boolean
  precise?: boolean
  children: React.ReactNode
}) {
  const date = new Date(session.lastActivity)
  const time = when(session.lastActivity)
  return (
    <li className="account-device">
      <span
        className={`grid size-9 place-items-center rounded-(--btn-corner) ${current ? 'bg-ember/12 text-ember' : 'bg-raised text-muted'}`}
      >
        <DeviceIcon device={session.device} />
      </span>
      <div className="min-w-0 [overflow-wrap:anywhere]">
        <p className="text-[14px] font-semibold">{session.device || 'Unknown device'}</p>
        <p className="mt-0.5 text-[13px] text-muted" title={time}>
          {session.country && session.country + ' · '}
          {precise || Number.isNaN(date.getTime()) ? time : ago(date)}
        </p>
      </div>
      {current ? <span className="text-[13px] font-semibold text-ember">This device</span> : children}
    </li>
  )
}
