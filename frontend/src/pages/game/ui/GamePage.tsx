import { Link, useParams } from 'react-router'
import { useGameAccess } from '@/entities/game'
import { ApiError, isUnauthenticated } from '@/shared/api/client'
import { Spinner } from '@/shared/ui'
import { StateScreen } from '@/shared/ui/StateScreen'
import { Scene } from './Scene'

export function GamePage() {
  const { id = '' } = useParams()
  const game = useGameAccess(id)

  if (game.isPending) return <Spinner label="Loading the game" />
  if (game.isError) {
    return isUnauthenticated(game.error) ? (
      <StateScreen
        page
        kind="error"
        title="Log in first"
        text="Log in to see this game."
        action={
          <Link to={`/login?next=/game/${id}`} className="state-go">
            Log in
          </Link>
        }
      />
    ) : game.error instanceof ApiError && game.error.status === 404 ? (
      <StateScreen
        page
        kind="error"
        title="This game is gone"
        text="It is not in the library any more."
        action={
          <Link to="/library" className="state-go">
            Back to the library
          </Link>
        }
      />
    ) : (
      // Only the hub's 404 says the game is gone; anything else is the hub or the network.
      <StateScreen
        page
        kind="error"
        title="The game did not load"
        text="The server may be down. Try again in a moment."
        action={
          <button type="button" className="state-go" onClick={() => void game.refetch()}>
            Try again
          </button>
        }
      />
    )
  }
  return <Scene key={game.data.game.id} {...game.data} />
}
