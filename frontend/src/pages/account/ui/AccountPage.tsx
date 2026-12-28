import { useQuery } from '@tanstack/react-query'
import { LogOut, Monitor, Shield, Tv } from 'lucide-react'
import { useNavigate } from 'react-router'
import { useStats } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { useLogout } from '@/features/auth'
import { AHEAD_MS } from '@/shared/api/cache'
import { catalogQuery } from '@/shared/api/queries'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import { AuthTitle } from '@/widgets/auth-scene'
import { AccountRow } from './AccountPanel'
import { AdminTools } from './AdminTools'
import { StationDownload, TvApp } from './Downloads'
import { PlaySection, StatsStrip } from './PlayerStats'
import { Preferences } from './Preferences'
import { Security } from './Security'
import { SessionsSection } from './SessionsSection'
import { SteamAccount } from './SteamAccount'
import './account.css'

export function AccountPage() {
  const { user } = useMe()
  const navigate = useNavigate()
  const logout = useLogout()
  const stats = useStats()
  const catalog = useQuery({ ...catalogQuery, staleTime: AHEAD_MS })
  if (!user) return null
  const admin = user.role === 'ADMIN'
  return (
    <>
      <div aria-hidden className="account-light absolute inset-0 -z-10">
        <ReticleGrid mask="form" className="-z-1" />
      </div>
      <div className="account" data-pad-scroll>
        <header className="account-profile">
          <div className="account-avatar" aria-hidden>
            {user.avatarUrl ? (
              <img src={user.avatarUrl} alt="" className="size-full object-cover" />
            ) : (
              <img alt="" src="/badges/player.svg" />
            )}
          </div>
          <div className="min-w-0 flex-1">
            <div className="auth-heading" title={user.username}>
              <AuthTitle title={user.username} />
            </div>
            <p className="text-[14px] text-muted [overflow-wrap:anywhere]">
              {user.email}
              {admin && <strong> · Admin</strong>}
            </p>
          </div>
          {!stats.isError && <StatsStrip stats={stats.data} />}
          <button
            className="account-logout tap-44 max-sm:w-9"
            data-pad-action="Log out"
            disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSettled: () => navigate('/') })}
            aria-label="Log out"
            title="Log out"
          >
            <LogOut size={15} aria-hidden /> <span className="max-sm:hidden">Log out</span>
          </button>
        </header>
        <div className="account-columns">
          <div className="account-column">
            <SessionsSection logout={logout} landing={!!user.steamId} />
            <Security email={user.email} />
          </div>
          <div className="account-column">
            <SteamAccount steamId={user.steamId} />
            <section data-pad-column className="account-setup">
              <h2>Connections &amp; setup</h2>
              <div className="account-list">
                <AccountRow icon={Monitor} label="Share your PC" value="Get the station" keep>
                  <StationDownload />
                </AccountRow>
                <AccountRow icon={Tv} label="Android TV" value="Pair TV">
                  <TvApp />
                </AccountRow>
                {admin && (
                  <AccountRow icon={Shield} label="Admin tools" keep>
                    <AdminTools />
                  </AccountRow>
                )}
              </div>
            </section>
            <Preferences />
          </div>
          {stats.isError ? (
            <section data-pad-column className="account-play">
              <h2>Your play</h2>
              <div className="account-list">
                <button className="account-row" onClick={() => void stats.refetch()}>
                  Play stats unavailable. Try again
                </button>
              </div>
            </section>
          ) : (
            <PlaySection stats={stats.data} games={catalog.data?.games ?? []} loading={catalog.isPending} />
          )}
        </div>
      </div>
    </>
  )
}
