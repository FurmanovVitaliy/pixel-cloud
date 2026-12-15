import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link2, LogOut, Monitor, Smartphone, Tablet, Tv } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { authApi } from '../api/auth'
import { ApiError } from '../api/client'
import { stationBinaryUrl, stationsApi, tvApkMetaUrl, tvApkUrl } from '../api/stations'
import type { AuthSession } from '../api/types'
import { thisDevice } from '../auth/thisDevice'
import { useLogout, useMe } from '../auth/useMe'
import { keysActions } from '../keys/useKeys'
import { PasswordSection } from '../components/PasswordSection'
import { PlaySection, StatsStrip } from '../components/PlayerStats'
import { gamesApi } from '../api/games'
import { OpenSaves } from '../components/PlayerKeys'
import { PrivacyLink } from '../components/SteamBar'
import { useStats } from '../lib/useStats'
import { useSteamLink } from '../lib/useSteamLink'
import { Alert, Button, CopyButton, Field, fileLinkClass } from '../components/ui'
import { PixelField } from '../components/PixelField'
import { AHEAD_MS } from '../nav/prefetch'
import { when } from '../lib/when'
import { trackScrollTop } from '../lib/scrollFade'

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

export function AccountPage() {
  const { user } = useMe()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const logout = useLogout()
  const [allSessions, setAllSessions] = useState(false)
  const stats = useStats()
  const catalog = useQuery({ queryKey: ['catalog'], queryFn: gamesApi.list, staleTime: AHEAD_MS })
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

  if (!user) return null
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
  const logOut = () => logout.mutate(undefined, { onSettled: () => navigate('/') })

  return (
    // The profile stays put above the sections. One column on a phone or a tablet,
    // the whole body scrolling: play, the login, then Steam, the station and the TV app.
    // From 1024px the login is the left column and play with the machines is the right one.
    // On an ultrawide screen the station and the TV app are a third column. The owner's tools
    // stay under the password. Every column scrolls on its own and fades where the screen
    // cuts it, so nothing is cut without a sign.
    // Each column's head dissolves once it scrolls (scroll-fade-head), so a section never ends on
    // the hard line under the profile.
    <div className="flex h-full flex-col pt-8 sm:pt-10 short:pt-3" onScrollCapture={trackScrollTop}>
      <PixelField at="50% 25%" fixed={false} />
      {/* On a short phone screen, the stats wrap before squeezing the profile. */}
      <div className="flex shrink-0 flex-wrap items-center gap-4 border-b border-line pb-6 sm:gap-5 sm:pb-8 short:pb-3">
        <div className="grid size-14 shrink-0 place-items-center overflow-hidden rounded-full bg-raised text-[22px] font-bold text-ink uppercase sm:size-16 sm:text-[26px] short:size-10 short:text-[18px]">
          {user.avatarUrl ? <img src={user.avatarUrl} alt="" className="size-full object-cover" /> : user.username[0]}
        </div>
        <div className="min-w-0 flex-1 short:max-lg:basis-48">
          <h1 className="truncate text-h1 font-bold tracking-[-0.02em] short:text-h2">{user.username}</h1>
          <p className="flex min-w-0 gap-2 text-[15px] text-muted">
            <span className="truncate short:max-lg:text-clip short:max-lg:whitespace-normal short:max-lg:wrap-anywhere">
              {user.email}
            </span>
            {user.role === 'ADMIN' && <span className="shrink-0 font-sans font-semibold text-ink">Admin</span>}
          </p>
        </div>
        {/* Under the name on a phone, centred; on a tablet in line with the name. */}
        {/* Until the stats come the strip holds its place unseen. */}
        {!stats.isError && (
          <div
            aria-hidden={!stats.data || undefined}
            className={`max-lg:order-last max-lg:basis-full max-sm:flex max-sm:justify-center sm:max-lg:pl-[84px] short:basis-auto short:pl-0! ${stats.data ? '' : 'invisible'}`}
          >
            <StatsStrip stats={stats.data} />
          </div>
        )}
        {/* The gamepad's focus lands here when the page opens. */}
        <span data-pad-landing className="shrink-0">
          {/* A phone keeps only the icon, as End session does, so the email beside it is not cut short. */}
          <Button
            variant="quiet"
            className="shrink-0 max-sm:w-11 max-sm:px-0"
            disabled={logout.isPending}
            onClick={logOut}
            aria-label="Log out"
            title="Log out"
          >
            <LogOut className="size-4" aria-hidden /> <span className="max-sm:hidden">Log out</span>
          </Button>
        </span>
      </div>

      <div
        data-pad-scroll
        className="flex min-h-0 flex-1 flex-col gap-8 pt-8 short:pt-4 max-lg:scroll-fade-head max-lg:overflow-y-auto lg:grid lg:grid-cols-2 lg:grid-rows-[minmax(0,1fr)] lg:gap-14 lg:overflow-hidden ultra:grid-cols-3"
      >
        {/* The login. On a phone these sections join the one scrolling column. */}
        <div className="max-lg:contents lg:col-start-1 lg:flex lg:min-h-0 lg:flex-col lg:gap-8 lg:scroll-fade-head lg:overflow-y-auto [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8">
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
          <PasswordSection email={user.email} className="max-lg:order-4" />
          {user.role === 'ADMIN' && (
            <div className="flex min-w-0 shrink-0 flex-col gap-8 border-t border-line pt-8 max-lg:order-8 [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8">
              <Invites />
              <BlockUser />
            </div>
          )}
        </div>

        {/* Play, then the machines. On an ultrawide screen the station and the TV app
            leave this column and scroll on their own. */}
        <div
          data-pad-scroll
          className="max-lg:contents lg:col-start-2 lg:flex lg:min-h-0 lg:flex-col lg:gap-8 lg:scroll-fade-head lg:overflow-y-auto ultra:col-span-2 ultra:grid! ultra:grid-cols-2! ultra:grid-rows-[minmax(0,1fr)]! ultra:gap-14! ultra:overflow-visible! ultra:p-0! ultra:[mask-image:none]!"
        >
          <div
            data-pad-scroll
            className="max-lg:contents lg:contents ultra:flex! ultra:min-h-0! ultra:flex-col! ultra:gap-8! ultra:scroll-fade-head! ultra:overflow-y-auto! [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8"
          >
            {!stats.isError && <PlaySection stats={stats.data} games={catalog.data?.games ?? []} />}
            <OpenSaves account={user.email} className="max-lg:order-2" />
            <SteamAccount steamId={user.steamId} />
          </div>
          <div
            data-pad-scroll
            className="max-lg:contents lg:contents ultra:flex! ultra:min-h-0! ultra:flex-col! ultra:gap-8! ultra:scroll-fade-head! ultra:overflow-y-auto! [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8"
          >
            <StationDownload />
            <TvApp />
          </div>
        </div>
      </div>
    </div>
  )
}

// The sessions' bar: "Show more" on the left, "Log out everywhere" on the right, one row at every
// width. Logging out everywhere is asked once more, in place: "Show more" leaves to the left, the
// question comes in where it was, and Cancel opens beside the same red button, which now answers.
// The question shows only where it fits whole on the row without moving the buttons; a sentence
// cut short or buttons pushed aside read worse than no sentence.
const QUESTION = 'End every session, this one too?'
// A second press too soon after the first is the same double-click, not an answer.
const ANSWER_AFTER_MS = 400

function SessionsBar({
  more,
  expanded,
  onMore,
  everywhere,
  busy,
  onEverywhere,
}: {
  more: number
  expanded: boolean
  onMore: () => void
  everywhere: boolean
  busy: boolean
  onEverywhere: () => void
}) {
  const [asking, setAsking] = useState(false)
  const [askedAt, setAskedAt] = useState(0)
  const [fits, setFits] = useState(false)
  const row = useRef<HTMLDivElement>(null)
  const main = useRef<HTMLButtonElement>(null)
  const cancel = useRef<HTMLButtonElement>(null)
  const question = useRef<HTMLParagraphElement>(null)

  // The room the question would have beside both buttons once Cancel is open.
  useLayoutEffect(() => {
    const measure = () => {
      if (!row.current || !main.current || !cancel.current || !question.current) return
      const room = row.current.clientWidth - main.current.offsetWidth - (cancel.current.offsetWidth + 8) - 16
      setFits(question.current.scrollWidth <= room)
    }
    measure()
    const resized = new ResizeObserver(measure)
    if (row.current) resized.observe(row.current)
    document.fonts?.ready.then(measure)
    return () => resized.disconnect()
  }, [everywhere])

  // The pressed button's partner takes the focus: Cancel, the safe answer, on the question;
  // the red button again after Cancel, which closes under the focus.
  const opened = useRef(false)
  useEffect(() => {
    if (asking) cancel.current?.focus({ preventScroll: true })
    else if (opened.current) {
      const active = document.activeElement
      if (!active || active === document.body || active === cancel.current) main.current?.focus({ preventScroll: true })
    }
    opened.current = asking
  }, [asking])

  if (!more && !everywhere) return null
  const fade = 'transition-[opacity,translate] duration-(--dur-4) ease-out-expo motion-reduce:transition-none'
  return (
    <div ref={row} className="mt-5 flex items-center gap-4">
      {/* "Show more" and the question share one place on the left. */}
      <div className="grid min-w-0 flex-1 items-center [&>*]:col-start-1 [&>*]:row-start-1">
        {more > 0 && (
          <Button
            variant="quiet"
            aria-expanded={expanded}
            inert={asking}
            className={`shrink-0 justify-self-start whitespace-nowrap max-sm:px-3.5 ${fade} ${asking ? 'pointer-events-none -translate-x-3 opacity-0' : ''}`}
            onClick={onMore}
          >
            {/* A phone keeps it short, so it never takes two lines beside the red button. */}
            {expanded ? (
              'Show fewer'
            ) : (
              <>
                <span className="max-sm:hidden">Show </span>
                {more} more
              </>
            )}
          </Button>
        )}
        {everywhere && (
          <p
            ref={question}
            aria-hidden={!(asking && fits)}
            className={`max-w-full justify-self-start overflow-hidden text-[14px] whitespace-nowrap text-ink ${fade} ${
              asking && fits ? 'opacity-100 delay-75' : 'pointer-events-none translate-x-3 opacity-0'
            }`}
          >
            {QUESTION}
          </p>
        )}
      </div>
      {everywhere && (
        <div className="flex shrink-0 items-center">
          <Button
            ref={main}
            variant="quiet"
            className="text-danger! max-sm:px-3.5"
            disabled={busy}
            aria-label={asking ? `${QUESTION} Log out everywhere` : undefined}
            onClick={() => {
              if (!asking) {
                setAsking(true)
                setAskedAt(performance.now())
              } else if (performance.now() - askedAt > ANSWER_AFTER_MS) onEverywhere()
            }}
          >
            Log out everywhere
          </Button>
          {/* Cancel opens beside it; closed, it takes no room and no focus. */}
          <div
            inert={!asking}
            className={`grid transition-[grid-template-columns,opacity] duration-(--dur-4) ease-out-expo motion-reduce:transition-none ${
              asking ? 'grid-cols-[1fr] opacity-100' : 'grid-cols-[0fr] opacity-0'
            }`}
          >
            <div className="min-w-0 overflow-hidden">
              <div className="w-max pl-2">
                <Button ref={cancel} variant="quiet" className="max-sm:px-3.5" onClick={() => setAsking(false)}>
                  Cancel
                </Button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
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

function BlockUser() {
  const [email, setEmail] = useState('')
  const block = useMutation({
    mutationFn: () => authApi.blockUser(email.trim()),
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    block.mutate()
  }
  const notFound = block.error instanceof ApiError && block.error.status === 404

  return (
    <section className="shrink-0">
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Block a user</h2>
      <p className="mt-1 text-[14px] text-muted">A blocked user can no longer log in or play.</p>
      <form onSubmit={submit} className="mt-6 flex flex-wrap items-end justify-end gap-3">
        <div className="min-w-[min(100%,240px)] flex-1">
          <Field
            compact
            label="Email"
            name="block-email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        {/* The field keeps a line for its note under it: the button sits level with the input. */}
        <Button
          type="submit"
          variant="outline"
          className="tap-44 h-9! mb-6 shrink-0"
          disabled={!email || block.isPending}
        >
          Block
        </Button>
      </form>
      <div className="mt-4">
        {block.isSuccess && <Alert kind="success">{email} is blocked.</Alert>}
        {block.isError && (
          <Alert kind="error">{notFound ? 'No user with this email.' : 'The user was not blocked.'}</Alert>
        )}
      </div>
    </section>
  )
}

// Invites are the only way to create an account. A new code is shown once. Who
// registered with an invite is not kept, so there is no list of them.
function Invites() {
  const create = useMutation({
    mutationFn: authApi.createInvite,
    onSuccess: (data) => {
      const link = `${location.origin}/register?invite=${encodeURIComponent(data.code)}`
      navigator.clipboard.writeText(link).catch(() => {})
    },
  })
  const revoke = useMutation({
    mutationFn: (id: string) => authApi.revokeInvite(id),
    onSuccess: () => create.reset(),
  })
  const link = create.data && `${location.origin}/register?invite=${encodeURIComponent(create.data.code)}`

  return (
    <section className="@container flex shrink-0 flex-col">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 @max-[21rem]:w-full @max-[21rem]:flex-none">
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Invite a friend</h2>
          <p className="mt-1 text-[14px] text-muted">Invite-only. Each code works once, for 7 days.</p>
        </div>
        <Button
          variant="outline"
          className="ml-auto tap-44 h-9! shrink-0"
          disabled={create.isPending}
          onClick={() => create.mutate()}
        >
          {create.isPending ? 'Creating…' : 'New invite'}
        </Button>
      </div>

      {/* The generated link is shown once and must stay visible, so it sits above the scrollable list. */}
      <div className="mt-4 shrink-0 space-y-4 empty:hidden">
        {create.isError && <Alert kind="error">The invite was not created.</Alert>}
        {create.data && (
          <Alert kind="success">
            Copied to clipboard. Send this link now: the code is not shown again.
            <span className="tabular mt-2 block font-semibold break-all select-all">{link}</span>
            <button
              type="button"
              className="mt-2 font-semibold underline decoration-2 disabled:opacity-60"
              disabled={revoke.isPending}
              onClick={() => create.data && revoke.mutate(create.data.id)}
            >
              {revoke.isPending ? 'Revoking…' : 'Revoke this invite'}
            </button>
          </Alert>
        )}
        {revoke.isSuccess && !create.data && (
          <Alert kind="success">The invite is revoked; the link no longer works.</Alert>
        )}
        {revoke.isError && <Alert kind="error">The invite was not revoked: it may already be used.</Alert>}
      </div>
    </section>
  )
}

// A download for a computer: on a touch screen the button gives way to where to find it.
function OnComputer() {
  return (
    <span className="ml-auto hidden h-9 shrink-0 items-center gap-2 text-[13px] font-medium text-faint touch:flex">
      <Monitor className="size-4" aria-hidden /> On a computer
    </span>
  )
}

type TvApkMeta = { versionName?: string }

// StationDownload gives the player the station and a one-time code to install it with. The
// station waits until the owner accepts it.
function StationDownload() {
  const create = useMutation({ mutationFn: stationsApi.createInstallCode })
  const command =
    create.data && `chmod +x pixel-cloud-station && sudo ./pixel-cloud-station install -code ${create.data.code}`

  return (
    <section className="@container flex min-w-0 shrink-0 flex-col border-t border-line pt-8 max-lg:order-6 ultra:border-t-0 ultra:pt-0">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 @max-[21rem]:w-full @max-[21rem]:flex-none">
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Share your PC</h2>
          <p className="mt-1 text-[14px] text-muted">
            Run a station on a Linux PC with Docker and a GPU. It starts serving once the owner accepts it.
          </p>
        </div>
        <Button
          variant="outline"
          className="ml-auto tap-44 h-9! shrink-0 touch:hidden"
          disabled={create.isPending}
          onClick={() => create.mutate()}
        >
          {create.isPending ? 'Preparing…' : 'Get the station'}
        </Button>
        <OnComputer />
      </div>

      <div className="mt-4 shrink-0 space-y-4 empty:hidden">
        {create.isError && <Alert kind="error">The install code was not made. Try again.</Alert>}
        {create.data && (
          <Alert kind="success">
            <ol className="list-decimal space-y-2 pl-5">
              <li>
                <a className="font-semibold underline decoration-2" href={stationBinaryUrl} download>
                  Download the station
                </a>
              </li>
              <li>
                In the folder you saved it to, run:
                <span className="mt-1 flex items-start gap-1 rounded-[8px] bg-ground/60 py-1 pr-1 pl-3">
                  <code className="min-w-0 flex-1 py-1 font-semibold break-words select-all">{command}</code>
                  <CopyButton text={command!} label="Copy the command" />
                </span>
              </li>
              <li>Answer its questions, then wait: the owner sees who installed it and lets it in.</li>
            </ol>
            <p className="mt-2 text-[13px]">
              The code works once, until {when(create.data.expiresAt)}. It is not shown again.
            </p>
          </Alert>
        )}
      </div>
    </section>
  )
}

// TvApp is the Android TV build publish.sh puts on the site. The version comes
// from the same JSON the television reads.
function TvApp() {
  const meta = useQuery({
    queryKey: ['tv-apk'],
    retry: false,
    queryFn: async (): Promise<TvApkMeta | null> => {
      try {
        const res = await fetch(tvApkMetaUrl)
        if (!res.ok) return null
        const body = (await res.json()) as TvApkMeta
        const versionName = typeof body.versionName === 'string' ? body.versionName : undefined
        if (!versionName) return null
        return { versionName }
      } catch {
        return null
      }
    },
  })
  const version = meta.data?.versionName

  return (
    <section className="@container flex min-w-0 shrink-0 flex-col max-lg:order-7">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 @max-[21rem]:w-full @max-[21rem]:flex-none">
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Android TV</h2>
          <p className="mt-1 text-[14px] text-muted">
            The PixelCloud client app for a television. Better user experience on your TV.
            {version ? ` Version ${version}.` : ''}
          </p>
        </div>
        <a className={`${fileLinkClass} ml-auto touch:hidden`} href={tvApkUrl} download>
          Download the app
        </a>
        <OnComputer />
      </div>
    </section>
  )
}

// What the gateway tells after Steam sent the browser back.
const steamOutcomes: Record<string, { kind: 'error' | 'success'; text: string }> = {
  linked: { kind: 'success', text: 'Your Steam account is linked.' },
  taken: {
    kind: 'error',
    text: 'This Steam account is linked to another player.',
  },
  refused: {
    kind: 'error',
    text: 'Steam did not confirm the account. Try again.',
  },
  expired: { kind: 'error', text: 'The link took too long. Start it again.' },
  login: {
    kind: 'error',
    text: 'Your login ended while you were on Steam. Log in and link again.',
  },
  error: {
    kind: 'error',
    text: 'The Steam account was not linked. Try again.',
  },
}

// SteamAccount links the player's Steam account: in the steam mode they play the games it owns.
// The player signs in on Steam's own page; the site never sees the Steam password.
function SteamAccount({ steamId }: { steamId?: string }) {
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  const link = useSteamLink()
  const unlink = useMutation({
    mutationFn: authApi.steamUnlink,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['me'] })
      queryClient.invalidateQueries({ queryKey: ['catalog'] })
    },
  })
  const outcome = steamOutcomes[params.get('steam') ?? '']
  const dismiss = () =>
    setParams(
      (p) => {
        p.delete('steam')
        return p
      },
      { replace: true },
    )

  return (
    <section className="flex w-full min-w-0 shrink-0 flex-col max-lg:order-5">
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Steam</h2>
      <p className="mt-1 text-[14px] text-muted">
        Play the Steam games your account owns. You sign in on Steam&apos;s page; we never see your password. During a
        session the station holds your Steam sign-in — only play on stations you trust.
      </p>
      <p className="mt-1">
        <PrivacyLink />
      </p>
      <div className="mt-6 flex items-center justify-between gap-3">
        {steamId ? (
          <>
            <a
              href={`https://steamcommunity.com/profiles/${steamId}`}
              target="_blank"
              rel="noreferrer"
              className="hit-area tabular min-w-0 text-[15px] font-semibold break-all transition-colors duration-(--dur-2) ease-out-expo hover:text-ember"
            >
              {steamId}
            </a>
            <Button variant="quiet" className="shrink-0" disabled={unlink.isPending} onClick={() => unlink.mutate()}>
              Unlink
            </Button>
          </>
        ) : (
          <Button
            variant="outline"
            className="ml-auto tap-44 h-9! shrink-0"
            disabled={link.isPending}
            onClick={() => link.mutate()}
          >
            <Link2 className="size-4" aria-hidden /> Link Steam
          </Button>
        )}
      </div>
      <div className="mt-4 space-y-3" onClick={dismiss}>
        {outcome && <Alert kind={outcome.kind}>{outcome.text}</Alert>}
        {link.isError && <Alert kind="error">Linking is not available right now.</Alert>}
        {unlink.isError && <Alert kind="error">The Steam account was not unlinked. Try again.</Alert>}
      </div>
    </section>
  )
}
