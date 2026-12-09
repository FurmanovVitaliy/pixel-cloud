import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link2, LogOut, Monitor, Smartphone, Tablet, Tv } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type FormEvent } from 'react'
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
import { Spinner } from '../components/Spinner'
import { PrivacyLink } from '../components/SteamBar'
import { useStats } from '../lib/useStats'
import { useSteamLink } from '../lib/useSteamLink'
import { Alert, Button, Field } from '../components/ui'
import { PixelField } from '../components/PixelField'

// How many sessions the list shows before "Show more": this device and the latest others.
const SESSIONS_SHOWN = 3

const when = (iso: string) => {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

// The device names auth gives are "<browser> on <OS>", or "PixelCloud TV app".
function DeviceIcon({ device }: { device: string }) {
  const props = { className: 'size-[18px]', 'aria-hidden': true }
  if (/tv app/i.test(device)) return <Tv {...props} />
  if (/ipad/i.test(device)) return <Tablet {...props} />
  if (/ios|iphone|android/i.test(device)) return <Smartphone {...props} />
  return <Monitor {...props} />
}

// Fits shows one line of text in the room it is given, or nothing. A cut-off sentence
// ("End every session, …") reads as a broken label, so the line is all or nothing.
function Fits({ text }: { text: string }) {
  const slot = useRef<HTMLSpanElement>(null)
  const [show, setShow] = useState(false)
  useLayoutEffect(() => {
    const el = slot.current
    if (!el) return
    let dead = false
    // Measured again once the face loads: a fallback font is a different width.
    const fit = () => {
      if (dead || !el.isConnected) return
      const probe = document.createElement('span')
      probe.textContent = text
      probe.style.cssText = `position:fixed;left:-9999px;top:0;white-space:nowrap;visibility:hidden;font:${getComputedStyle(el).font}`
      document.body.appendChild(probe)
      const need = probe.getBoundingClientRect().width
      probe.remove()
      setShow(el.clientWidth + 0.5 >= need)
    }
    fit()
    const ro = new ResizeObserver(fit)
    ro.observe(el)
    document.fonts?.ready.then(fit)
    return () => {
      dead = true
      ro.disconnect()
    }
  }, [text])
  return (
    <span ref={slot} className="min-w-0 flex-1 text-[14px] text-ink">
      {show && <span className="whitespace-nowrap">{text}</span>}
    </span>
  )
}

export function AccountPage() {
  const { user } = useMe()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const logout = useLogout()
  const [allSessions, setAllSessions] = useState(false)
  const [confirmAll, setConfirmAll] = useState(false)
  const stats = useStats()
  const catalog = useQuery({ queryKey: ['catalog'], queryFn: gamesApi.list })
  const sessions = useQuery({
    queryKey: ['sessions'],
    queryFn: authApi.sessions,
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
  const listed = allSessions ? active : active.slice(0, SESSIONS_SHOWN)
  const logOut = () => logout.mutate(undefined, { onSettled: () => navigate('/') })

  return (
    // The profile stays put above the sections. One column on a phone or a tablet,
    // the whole body scrolling: play, the login, then Steam, the station and the TV app.
    // From 1024px the login is the left column and play with the machines is the right one.
    // On an ultrawide screen the station and the TV app are a third column. The owner's tools
    // stay under the password. Every column scrolls on its own and fades where the screen
    // cuts it, so nothing is cut without a sign.
    <div className="flex h-full flex-col pt-8 sm:pt-10">
      <PixelField at="50% 25%" />
      <div className="flex shrink-0 flex-wrap items-center gap-4 border-b border-line pb-6 sm:gap-5 sm:pb-8">
        <div className="grid size-14 shrink-0 place-items-center overflow-hidden rounded-full bg-raised text-[22px] font-bold text-ink uppercase sm:size-16 sm:text-[26px]">
          {user.avatarUrl ? <img src={user.avatarUrl} alt="" className="size-full object-cover" /> : user.username[0]}
        </div>
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-h1 font-bold tracking-[-0.02em]">{user.username}</h1>
          <p className="flex min-w-0 gap-2 text-[15px] text-muted">
            <span className="truncate">{user.email}</span>
            {user.role === 'ADMIN' && <span className="shrink-0 font-sans font-semibold text-ink">Admin</span>}
          </p>
        </div>
        {stats.data && (
          <div className="max-lg:order-last max-lg:basis-full">
            <StatsStrip stats={stats.data} />
          </div>
        )}
        <Button variant="quiet" className="shrink-0" disabled={logout.isPending} onClick={logOut}>
          <LogOut className="size-4" aria-hidden /> Log out
        </Button>
      </div>

      <div className="flex min-h-0 flex-1 flex-col gap-8 pt-8 max-lg:scroll-fade max-lg:overflow-y-auto lg:grid lg:grid-cols-2 lg:grid-rows-[minmax(0,1fr)] lg:gap-14 lg:overflow-hidden ultra:grid-cols-3">
        {/* The login. On a phone these sections join the one scrolling column. */}
        <div className="max-lg:contents lg:col-start-1 lg:flex lg:min-h-0 lg:flex-col lg:gap-8 lg:scroll-fade lg:overflow-y-auto [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8">
          <section className="flex min-w-0 flex-col max-lg:order-3 max-lg:border-t max-lg:border-line max-lg:pt-8">
            <h2 className="text-h2 font-bold tracking-[-0.01em]">Where you are logged in</h2>
            <p className="mt-1 text-[14px] text-muted">End a session you do not recognise.</p>

            <div className="mt-5">
              {sessions.isPending ? (
                <Spinner label="Loading sessions" />
              ) : sessions.isError ? (
                <Alert kind="error">The session list did not load.</Alert>
              ) : (
                <ul>
                  {listed.map((s) => (
                    <SessionRow
                      key={s.sessionId}
                      session={s}
                      current={s.sessionId === current}
                      busy={revoke.isPending && revoke.variables === s.sessionId}
                      onRevoke={() => revoke.mutate(s.sessionId)}
                    />
                  ))}
                </ul>
              )}
              {revoke.isError && (
                <div className="mt-4">
                  <Alert kind="error">The session was not ended. Try again.</Alert>
                </div>
              )}
              {/* One line. "Show more" stays on the left. The question takes the left of
                  whatever room remains and is left out entirely when that room is shorter
                  than the sentence — it is never cut down to an ellipsis. Without "Show
                  more" the question therefore starts at the left edge. The two buttons
                  stay on the right. mt-5 matches the gap between two "End session" buttons.
                  Under 370px "Show more" itself does not fit, so it goes away. */}
              <div className="@container mt-5 flex min-w-0 flex-nowrap items-center gap-2">
                {active.length > SESSIONS_SHOWN && (
                  <Button
                    variant="quiet"
                    aria-expanded={allSessions}
                    className="shrink-0 @max-[370px]:hidden"
                    onClick={() => setAllSessions((v) => !v)}
                  >
                    {allSessions ? 'Show fewer' : `Show ${active.length - SESSIONS_SHOWN} more`}
                  </Button>
                )}
                {/* Every session ends, this one too: asked once more, in place. */}
                {active.length > 1 &&
                  (confirmAll ? (
                    <>
                      <Fits text="End every session, this one too?" />
                      <Button
                        variant="quiet"
                        className="shrink-0 text-danger!"
                        disabled={revokeAll.isPending}
                        onClick={() => revokeAll.mutate()}
                      >
                        Log out everywhere
                      </Button>
                      <Button variant="quiet" className="shrink-0" onClick={() => setConfirmAll(false)}>
                        Cancel
                      </Button>
                    </>
                  ) : (
                    <Button
                      variant="quiet"
                      className="ml-auto shrink-0 text-danger!"
                      onClick={() => setConfirmAll(true)}
                    >
                      Log out everywhere
                    </Button>
                  ))}
              </div>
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
          className="max-lg:contents lg:col-start-2 lg:flex lg:min-h-0 lg:flex-col lg:gap-8 lg:scroll-fade lg:overflow-y-auto ultra:col-span-2 ultra:grid! ultra:grid-cols-2! ultra:grid-rows-[minmax(0,1fr)]! ultra:gap-14! ultra:overflow-visible! ultra:p-0! ultra:[mask-image:none]!"
        >
          <div
            data-pad-scroll
            className="max-lg:contents lg:contents ultra:flex! ultra:min-h-0! ultra:flex-col! ultra:gap-8! ultra:scroll-fade! ultra:overflow-y-auto! [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8"
          >
            {stats.data && <PlaySection stats={stats.data} games={catalog.data?.games ?? []} />}
            <OpenSaves account={user.email} className="max-lg:order-2" />
            <SteamAccount steamId={user.steamId} />
          </div>
          <div
            data-pad-scroll
            className="max-lg:contents lg:contents ultra:flex! ultra:min-h-0! ultra:flex-col! ultra:gap-8! ultra:scroll-fade! ultra:overflow-y-auto! [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8"
          >
            <StationDownload />
            <TvApp />
          </div>
        </div>
      </div>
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
    // On a phone the button goes under the text, so the device and the time keep the width.
    <li className="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-1 py-4 sm:grid-cols-[auto_1fr_auto]">
      <span
        className={`grid size-10 shrink-0 place-items-center rounded-[10px] ${current ? 'bg-ember/12 text-ember' : 'bg-raised text-muted'}`}
      >
        <DeviceIcon device={session.device} />
      </span>
      <div className="min-w-0 flex-1">
        <p className="font-sans flex flex-wrap items-center gap-x-2 gap-y-1 text-[15px] font-semibold [overflow-wrap:anywhere]">
          {session.device || 'Unknown device'}
          {current && (
            <span className="inline-flex h-5 items-center rounded-full bg-ember/12 px-2 text-[11px] font-bold tracking-[0.04em] text-ember uppercase">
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
          className="max-sm:col-start-2 max-sm:justify-self-end text-danger/85! hover:text-danger!"
        >
          {busy ? 'Ending…' : 'End session'}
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
        <Button type="submit" variant="outline" className="h-9! mb-6 shrink-0" disabled={!email || block.isPending}>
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
          className="ml-auto h-9! shrink-0"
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

// The outlined row action. A file link is an anchor: a router link would open the download
// path as a page.
const fileLink =
  'relative inline-flex h-9 shrink-0 items-center justify-center rounded-[8px] border border-line bg-ground px-5 text-[13px] font-semibold uppercase tracking-[0.04em] text-ink transition-[background-color,color,transform,opacity] duration-200 ease-out-expo hover:bg-surface active:scale-[0.97]'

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
          className="ml-auto h-9! shrink-0"
          disabled={create.isPending}
          onClick={() => create.mutate()}
        >
          {create.isPending ? 'Preparing…' : 'Get the station'}
        </Button>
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
                <code className="mt-1 block rounded-[8px] bg-ground/60 px-3 py-2 font-semibold break-words select-all">
                  {command}
                </code>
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
        <a className={`${fileLink} ml-auto`} href={tvApkUrl} download>
          Download the app
        </a>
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
              className="tabular min-w-0 text-[15px] font-semibold break-all hover:text-ember"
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
            className="ml-auto h-9! shrink-0"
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
