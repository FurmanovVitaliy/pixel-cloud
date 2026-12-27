import { useQuery } from '@tanstack/react-query'
import { Navigate } from 'react-router'
import { REFRESH_MS } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { demoCatalogQuery } from '@/shared/api/queries'
import { Spinner } from '@/shared/ui'
import { StateScreen } from '@/shared/ui/StateScreen'
import { DemoScene } from './DemoScene'

// What a guest may play: one game, so its page is the whole of the demo.
export function DemoPage() {
  const { user } = useMe()
  const catalog = useQuery({
    ...demoCatalogQuery,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })

  if (user) return <Navigate to="/library" replace />
  if (catalog.isPending) return <Spinner label="Loading the demo" />

  const game = catalog.data?.games[0]
  if (!catalog.data || !game)
    return (
      <StateScreen
        kind={catalog.isError ? 'error' : 'empty'}
        title={catalog.isError ? 'Demo unavailable' : 'Demo server offline'}
        text={
          catalog.isError
            ? 'The demo could not be loaded right now.'
            : 'The demo server is restarting or offline. Try again in a moment.'
        }
        action={
          <button type="button" className="state-go" onClick={() => void catalog.refetch()}>
            Try again
          </button>
        }
      />
    )

  return <DemoScene game={game} minutes={Math.max(1, Math.round(catalog.data.sessionSeconds / 60))} />
}
