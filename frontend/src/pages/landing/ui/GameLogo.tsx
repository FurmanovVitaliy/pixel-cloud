import { Clock3, Star } from 'lucide-react'
import { formatPlaytime, formatRelativeDate, GameMark, type GameActivity } from '@/entities/game'
import type { Game } from '@/shared/api/types'
import { Swap } from '@/shared/ui/Swap'

interface GameLogoProps {
  game: Game
  eyebrow: string
  liveLabel?: string
  activity: GameActivity
}

// The label, the logo and the line about the player's time: three places of the page's grid.
export function GameLogo({ game, eyebrow, liveLabel, activity }: GameLogoProps) {
  const facts = [game.genres?.[0], game.releaseDate || null, game.steamAppId ? 'Steam' : game.platform]
    .filter(Boolean)
    .join(' · ')

  const hasPlaytime = activity.playedMs > 0
  const hasLastPlayed = Boolean(activity.lastPlayedAt)

  return (
    <>
      <p className="home-eyebrow">
        <span className="home-eyebrow-rule" aria-hidden />
        {liveLabel && <span className="home-eyebrow-dot" aria-hidden />}
        <span className="truncate">{eyebrow}</span>
      </p>

      <GameMark game={game} />

      <div className="home-meta swaps">
        <Swap id={game.id} className="swap home-facts">
          {liveLabel ? (
            <>
              <Clock3 className="text-ember" aria-hidden />
              <span className="text-ink">{liveLabel}</span>
              {hasPlaytime && (
                <>
                  <span className="text-line-hover" aria-hidden>
                    ·
                  </span>
                  <span className="tabular">{formatPlaytime(activity.playedMs)} played</span>
                </>
              )}
            </>
          ) : hasPlaytime || hasLastPlayed ? (
            <>
              <Clock3 className="text-faint" aria-hidden />
              {hasPlaytime && <span className="tabular">{formatPlaytime(activity.playedMs)} played</span>}
              {hasPlaytime && hasLastPlayed && (
                <span className="text-line-hover" aria-hidden>
                  ·
                </span>
              )}
              {activity.lastPlayedAt && (
                <span className="truncate">Last played {formatRelativeDate(activity.lastPlayedAt)}</span>
              )}
            </>
          ) : (
            <>
              {game.rating > 0 && (
                <span className="tabular inline-flex shrink-0 items-center gap-1 font-semibold text-ink">
                  <Star className="fill-ember text-ember" aria-hidden />
                  {(game.rating / 10).toFixed(1)}
                  <span className="sr-only"> out of 10</span>
                </span>
              )}
              {game.rating > 0 && facts && (
                <span className="text-line-hover" aria-hidden>
                  ·
                </span>
              )}
              {facts && <span className="truncate">{facts}</span>}
            </>
          )}
        </Swap>
      </div>
    </>
  )
}
