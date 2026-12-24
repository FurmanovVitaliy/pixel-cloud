import { ArrowUpRight, Lock, Pin } from 'lucide-react'
import { Link } from 'react-router'
import { canPlay, useGameIntent, type playState } from '@/entities/game'
import { PLAY_ASK } from '@/features/play'
import { steamStoreUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { PixelArrow } from '@/shared/ui/PixelArrow'

export function HomeActions({
  game,
  resume,
  state,
  pinned,
  onTogglePin,
  onLaunch,
}: {
  game: Game
  resume: boolean
  state: ReturnType<typeof playState>
  pinned: boolean
  onTogglePin: () => void
  onLaunch: () => void
}) {
  const intent = useGameIntent(game)
  const playable = resume || canPlay(state)

  return (
    <div className="home-actions">
      {playable ? (
        <Link to={'/session/' + game.id} state={PLAY_ASK} data-pad-landing onClick={onLaunch} className="home-play">
          <span>{resume ? 'Resume' : 'Play now'}</span>
          <PixelArrow compact />
        </Link>
      ) : state === 'unlinked' ? (
        <Link to="/account?steam=1" data-pad-landing className="home-play">
          <span>Link Steam</span>
          <PixelArrow compact />
        </Link>
      ) : state === 'not-owned' && game.steamAppId ? (
        <a
          href={steamStoreUrl(game.steamAppId)}
          target="_blank"
          rel="noreferrer"
          data-pad-landing
          className="home-secondary"
        >
          <span>Steam store</span>
          <ArrowUpRight aria-hidden />
        </a>
      ) : (
        <button type="button" className="home-secondary" disabled>
          <Lock aria-hidden />
          <span>{state === 'hidden' ? 'Hidden in Steam' : 'Not owned'}</span>
        </button>
      )}

      <Link to={'/game/' + game.id} {...intent} className="home-secondary">
        <span>
          <span className="home-long">Game details</span>
          <span className="home-short">Info</span>
        </span>
        <ArrowUpRight aria-hidden />
      </Link>

      <button
        type="button"
        className="home-pin-btn"
        aria-label={(pinned ? 'Unpin ' : 'Pin ') + game.name}
        title={(pinned ? 'Unpin ' : 'Pin ') + game.name}
        aria-pressed={pinned}
        onClick={onTogglePin}
      >
        <Pin fill={pinned ? 'currentColor' : 'none'} aria-hidden />
      </button>
    </div>
  )
}
