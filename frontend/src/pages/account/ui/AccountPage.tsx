import { useQuery } from '@tanstack/react-query'
import { Gamepad2, LogOut, Monitor, Shield, Tv } from 'lucide-react'
import { useNavigate, useSearchParams } from 'react-router'
import { useStats } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { useLogout } from '@/features/auth'
import { AHEAD_MS } from '@/shared/api/cache'
import { gamesApi } from '@/shared/api/games'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import { AuthTitle } from '@/widgets/auth-scene'
import { AccountRow } from './AccountPanel'
import { AdminTools } from './AdminTools'
import { StationDownload, TvApp } from './Downloads'
import { PlaySection, StatsStrip } from './PlayerStats'
import { Preferences } from './Preferences'
import { Security } from './Security'
import { SteamAccount } from './SteamAccount'
import './account.css'

export function AccountPage() {
  const { user } = useMe()
  const navigate = useNavigate()
  const logout = useLogout()
  const stats = useStats()
  const catalog = useQuery({ queryKey: ['catalog'], queryFn: gamesApi.list, staleTime: AHEAD_MS })
  const [params, setParams] = useSearchParams()
  if (!user) return null
  const admin = user.role === 'ADMIN'
  return (
    <>
      <div aria-hidden className="account-light absolute inset-0 -z-10">
        <ReticleGrid className="auth-grid" />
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
            className="account-logout max-sm:w-11"
            disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSettled: () => navigate('/') })}
            aria-label="Log out"
            title="Log out"
          >
            <LogOut size={17} aria-hidden /> <span className="max-sm:hidden">Log out</span>
          </button>
        </header>
        <div className="account-columns">
          <div>
            {stats.isError ? (
              <button className="account-row" onClick={() => void stats.refetch()}>
                Play stats unavailable. Try again
              </button>
            ) : (
              <PlaySection stats={stats.data} games={catalog.data?.games ?? []} loading={catalog.isPending} />
            )}
            <Security email={user.email} logout={logout} />
          </div>
          <div>
            <section>
              <h2>Connections &amp; setup</h2>
              <div className="account-list">
                <AccountRow
                  icon={Gamepad2}
                  label="Steam"
                  value={user.steamId ? 'Linked' : 'Link account'}
                  initial={params.has('steam')}
                  onDismiss={() => {
                    if (params.has('steam'))
                      setParams(
                        (p) => {
                          p.delete('steam')
                          return p
                        },
                        { replace: true },
                      )
                  }}
                >
                  <SteamAccount steamId={user.steamId} />
                </AccountRow>
                <AccountRow icon={Monitor} label="Share your PC" value="Get the station" keep>
                  <StationDownload />
                </AccountRow>
                <AccountRow icon={Tv} label="Android TV" value="Pair TV">
                  <TvApp />
                </AccountRow>
                {admin && (
                  <AccountRow className="account-row admin-tools" icon={Shield} label="Admin tools" keep>
                    <AdminTools />
                  </AccountRow>
                )}
              </div>
            </section>
            <Preferences count={catalog.data?.games.length} />
          </div>
        </div>
      </div>
    </>
  )
}
