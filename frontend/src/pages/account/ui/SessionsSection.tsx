import { useQuery } from '@tanstack/react-query'
import { ChevronRight, Monitor, Smartphone, Tablet, Tv } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { ago } from '@/entities/game'
import type { useLogout } from '@/features/auth'
import { AHEAD_MS } from '@/shared/api/cache'
import { sessionsQuery } from '@/shared/api/queries'
import type { AuthSession } from '@/shared/api/types'
import { thisDevice } from '@/shared/lib/thisDevice'
import { when } from '@/shared/lib/when'
import { usePad } from '@/shared/pad/bindings'
import { Button } from '@/shared/ui'
import { buttonBase } from '@/shared/ui/classes'
import { AccountPanel } from './AccountPanel'
import { SessionConfirmation } from './SessionConfirmation'

// Where nothing stands beside the list: on a narrow screen.
const SESSIONS_SHOWN = 3
// The least height of a session's row there with the line over it, as account.css draws it.
const ROW_PX = 47
const hereClass = `${buttonBase} text-ember text-[13px]!`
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

// How many sessions the card shows before it pushes the section under it below the end of the column
// beside. The room is as high as that column leaves it, whatever is in it.
function useFit(room: RefObject<HTMLElement | null>) {
  const [fit, setFit] = useState(SESSIONS_SHOWN)
  useLayoutEffect(() => {
    const box = room.current
    if (!box) return
    const measure = () => {
      const style = getComputedStyle(box)
      if (style.contain !== 'size') return setFit(SESSIONS_SHOWN)
      // The card's borders, and View all with the space under it. The first session has no line over it.
      const taken = 2 + parseFloat(style.getPropertyValue('--row')) + 3 - 1
      setFit(Math.max(2, Math.floor((box.clientHeight - taken) / ROW_PX)))
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(box)
    return () => observer.disconnect()
  }, [room])
  return fit
}

export function SessionsSection({ logout, landing }: { logout: Logout; landing: boolean }) {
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
  const room = useRef<HTMLDivElement>(null)
  const fit = useFit(room)
  return (
    <section data-pad-column className="account-sessions" data-pad-landing={landing || undefined}>
      <h2>
        Active sessions{' '}
        {sessions.isSuccess && <span className="ml-1 text-[15px] font-medium text-muted">{active.length}</span>}
      </h2>
      <div ref={room} className="account-room" data-full={active.length >= fit || undefined}>
        {sessions.isPending ? (
          <div className="skeleton h-16 rounded-xl" role="status" aria-label="Loading sessions" />
        ) : sessions.isError ? (
          <button className="account-row" onClick={() => void sessions.refetch()}>
            Sessions unavailable. Try again
          </button>
        ) : !active.length ? (
          <p className="text-muted">No active sessions.</p>
        ) : (
          <div className="account-list">
            <ul>
              {active.slice(0, fit).map((s) => (
                <SessionRow key={s.sessionId} session={s} current={s.sessionId === current}>
                  {s.sessionId === current ? (
                    <AccountPanel
                      title="This device"
                      className={hereClass}
                      trigger="This device"
                      padAction="Details"
                      padKey="current-device"
                    >
                      <DeviceDetails session={s} />
                    </AccountPanel>
                  ) : (
                    <AccountPanel
                      title="End session?"
                      label={'End session on ' + (s.device || 'Unknown device')}
                      trigger="End"
                      className={endClass}
                      padAction="Review"
                    >
                      {(close) => <SessionConfirmation target={s} logout={logout} cancel={close} done={close} />}
                    </AccountPanel>
                  )}
                </SessionRow>
              ))}
            </ul>
            {active.length > 1 && (
              <AccountPanel
                className="account-row account-more"
                title="Active sessions"
                padKey="all-sessions"
                padAction="View all"
                label="View all active sessions"
                trigger={
                  <>
                    <span className="min-w-0 flex-1">View all</span>
                    {active.length > fit && (
                      <span className="text-[13px] font-medium text-muted">{active.length - fit} more</span>
                    )}
                    <ChevronRight aria-hidden size={16} className="shrink-0 text-faint" />
                  </>
                }
              >
                {(close) => <AllSessions {...list} close={close} />}
              </AccountPanel>
            )}
          </div>
        )}
      </div>
    </section>
  )
}

function DeviceDetails({ session }: { session: AuthSession }) {
  return (
    <div className="space-y-2">
      <strong>{session.device || 'Unknown device'}</strong>
      {session.country && <p>{session.country}</p>}
      {session.createdAt && <p>Signed in {when(session.createdAt)}</p>}
      <p>Last active {when(session.lastActivity)}</p>
    </div>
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
  const back = useRef<HTMLButtonElement>(null)
  const content = useRef<HTMLDivElement>(null)
  // The list can take focus only after React has removed its hidden attribute.
  useLayoutEffect(() => {
    if (target) back.current?.focus()
    else {
      opener.current?.focus()
      opener.current = null
    }
  }, [target])
  function cancel() {
    setTarget(undefined)
  }
  usePad(content, target && target !== 'everywhere' && target.sessionId === current ? { b: cancel } : null, {
    hints: { b: 'Back' },
  })
  function ask(button: HTMLButtonElement, next: AuthSession | 'everywhere') {
    opener.current = button
    setTarget(next)
  }
  return (
    <div ref={content}>
      <div hidden={!!target}>
        <ul>
          {active.map((s) => (
            <SessionRow key={s.sessionId} session={s} current={s.sessionId === current} precise>
              <button
                data-pad-action={s.sessionId === current ? 'Details' : 'Review'}
                className={s.sessionId === current ? hereClass : endClass}
                aria-label={
                  s.sessionId === current ? 'This device' : 'End session on ' + (s.device || 'Unknown device')
                }
                onClick={(e) => ask(e.currentTarget, s)}
              >
                {s.sessionId === current ? 'This device' : 'End'}
              </button>
            </SessionRow>
          ))}
        </ul>
        <Button variant="quiet" className="mt-4 text-danger!" onClick={(e) => ask(e.currentTarget, 'everywhere')}>
          Log out everywhere
        </Button>
      </div>
      {target &&
        (target !== 'everywhere' && target.sessionId === current ? (
          <div>
            <DeviceDetails session={target} />
            <Button className="mt-4" variant="outline" ref={back} data-pad-skip onClick={cancel}>
              Back
            </Button>
          </div>
        ) : (
          <SessionConfirmation target={target} logout={logout} done={close} cancel={cancel} />
        ))}
    </div>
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
    <li className="account-device" data-ring-row>
      <span
        className={`grid size-9 place-items-center rounded-(--btn-corner) ${current ? 'bg-ember/12 text-ember' : 'bg-raised text-muted'}`}
      >
        <DeviceIcon device={session.device} />
      </span>
      {/* One line; what does not fit beside the name goes under it. */}
      <div className="account-who flex min-w-0 flex-wrap items-baseline gap-x-2.5 [overflow-wrap:anywhere]">
        <p className="text-[14px] font-semibold">{session.device || 'Unknown device'}</p>
        <p className="text-[13px] text-muted" title={time}>
          {session.country && session.country + ' · '}
          {precise || Number.isNaN(date.getTime()) ? time : ago(date)}
        </p>
      </div>
      {children}
    </li>
  )
}
