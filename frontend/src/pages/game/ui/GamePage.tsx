import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useParams } from 'react-router'
import { AHEAD_MS } from '@/shared/api/cache'
import { ApiError, isUnauthenticated } from '@/shared/api/client'
import { gamesApi } from '@/shared/api/games'
import type { Catalog } from '@/shared/api/types'
import { Button, ButtonLink, Spinner } from '@/shared/ui'
import { StateScreen } from '@/shared/ui/StateScreen'
import { Scene } from './Scene'

export function GamePage() {
  const { id = '' } = useParams()
  const queryClient = useQueryClient()
  // The library already has this game. Paint it on the first frame instead of waiting on the detail
  // request and landing on a spinner.
  const game = useQuery({
    queryKey: ['game', id],
    queryFn: () => gamesApi.get(id),
    staleTime: AHEAD_MS,
    placeholderData: () => {
      const catalog = queryClient.getQueryData<Catalog>(['catalog'])
      const listed = catalog?.games.find((item) => item.id === id)
      return listed && catalog ? { game: listed, mode: catalog.mode, steam: catalog.steam } : undefined
    },
  })

  if (game.isPending) return <Spinner label="Loading the game" />
  if (game.isError) {
    return isUnauthenticated(game.error) ? (
      <StateScreen
        kind="error"
        title="Log in first"
        text="Log in to see this game."
        action={<ButtonLink to={`/login?next=/game/${id}`}>Log in</ButtonLink>}
      />
    ) : game.error instanceof ApiError && game.error.status === 404 ? (
      <StateScreen
        kind="error"
        title="Error!"
        text="This game is not in the library any more."
        action={<ButtonLink to="/library">Back to the library</ButtonLink>}
      />
    ) : (
      // Only the hub's 404 says the game is gone; anything else is the hub or the network.
      <StateScreen
        kind="error"
        title="Error!"
        text="The game did not load. The hub may be down — try again."
        action={<Button onClick={() => game.refetch()}>Try again</Button>}
      />
    )
  }
  return <Scene key={game.data.game.id} {...game.data} />
}
