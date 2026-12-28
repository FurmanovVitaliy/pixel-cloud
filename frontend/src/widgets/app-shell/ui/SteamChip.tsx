import { useQuery } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { useEffect, useReducer } from 'react'
import { ago, refreshedAt, steamTells } from '@/entities/game'
import { useSteamRefresh } from '@/features/steam-link'
import { AHEAD_MS } from '@/shared/api/cache'
import { catalogQuery } from '@/shared/api/queries'

// The player's Steam library in the bar: when Steam was last asked for it, and the press that asks again.
// It is here only while all is well; what is wrong with Steam is said in the library.
export function SteamChip() {
  const { data } = useQuery({ ...catalogQuery, staleTime: AHEAD_MS })
  const refresh = useSteamRefresh()
  // The bar stays while the pages change: the minutes go on by themselves.
  const [, tick] = useReducer((n: number) => n + 1, 0)
  useEffect(() => {
    const timer = window.setInterval(tick, 60_000)
    return () => window.clearInterval(timer)
  }, [])
  if (data?.mode !== 'MODE_STEAM' || !steamTells(data.steam)) return null
  const when = refreshedAt(data.steam)
  const words = when ? 'Steam · ' + ago(when) : 'Steam'
  return (
    <button
      type="button"
      data-pad-action="Refresh Steam"
      className="site-steam tap-44"
      aria-label={'Refresh the Steam library. ' + words}
      title="Refresh the Steam library"
      disabled={refresh.isPending}
      onClick={() => refresh.mutate()}
    >
      <RefreshCw aria-hidden data-busy={refresh.isPending || undefined} />
      <span className="tabular">{words}</span>
    </button>
  )
}
