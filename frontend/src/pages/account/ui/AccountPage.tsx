import { useQuery } from '@tanstack/react-query'
import { LogOut } from 'lucide-react'
import { useNavigate } from 'react-router'
import { useStats } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { useLogout } from '@/features/auth'
import { OpenSaves, PasswordSection } from '@/features/saves'
import { AHEAD_MS } from '@/shared/api/cache'
import { gamesApi } from '@/shared/api/games'
import { trackScrollTop } from '@/shared/lib/scrollFade'
import { Button } from '@/shared/ui'
import { PixelField } from '@/shared/ui/PixelField'
import { AdminTools } from './AdminTools'
import { StationDownload, TvApp } from './Downloads'
import { PlaySection, StatsStrip } from './PlayerStats'
import { SessionsSection } from './SessionsSection'
import { SteamAccount } from './SteamAccount'

export function AccountPage() {
  const { user } = useMe()
  const navigate = useNavigate()
  const logout = useLogout()
  const stats = useStats()
  const catalog = useQuery({ queryKey: ['catalog'], queryFn: gamesApi.list, staleTime: AHEAD_MS })
  if (!user) return null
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
      {/* A phone on its side keeps the profile to one low row, so the sections have the height. */}
      <div className="flex shrink-0 flex-wrap items-center gap-4 border-b border-line pb-6 sm:gap-5 sm:pb-8 short:pb-3">
        <div className="grid size-14 shrink-0 place-items-center overflow-hidden rounded-full bg-raised text-[22px] font-bold text-ink uppercase sm:size-16 sm:text-[26px] short:size-10 short:text-[18px]">
          {user.avatarUrl ? <img src={user.avatarUrl} alt="" className="size-full object-cover" /> : user.username[0]}
        </div>
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-h1 font-bold tracking-[-0.02em] short:text-h2">{user.username}</h1>
          <p className="flex min-w-0 gap-2 text-[15px] text-muted">
            <span className="truncate">{user.email}</span>
            {user.role === 'ADMIN' && <span className="shrink-0 font-sans font-semibold text-ink">Admin</span>}
          </p>
        </div>
        {/* Under the name on a phone, centred; on a tablet in line with the name. */}
        {/* Until the stats come the strip holds its place unseen. */}
        {!stats.isError && (
          <div
            aria-hidden={!stats.data || undefined}
            className={`max-lg:order-last max-lg:basis-full max-sm:flex max-sm:justify-center sm:max-lg:pl-[84px] short:order-none short:basis-auto short:pl-0! ${stats.data ? '' : 'invisible'}`}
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
          <SessionsSection logout={logout} />
          <PasswordSection email={user.email} className="max-lg:order-4" />
          {user.role === 'ADMIN' && <AdminTools />}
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
