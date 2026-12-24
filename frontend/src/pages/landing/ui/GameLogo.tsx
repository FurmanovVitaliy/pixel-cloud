import { Clock3, Star } from 'lucide-react'
import { useEffect, useState, type CSSProperties } from 'react'
import type { Game } from '@/shared/api/types'
import { formatPlaytime, formatRelativeDate, type GameActivity } from '../model/homeCatalog'
import { cachedLogo, loadTrimmedLogo, type TrimmedLogo } from '../model/logoTrim'
import { Swap } from './Swap'

interface GameLogoProps {
  game: Game
  eyebrow: string
  liveLabel?: string
  activity: GameActivity
}

type Face = { key: string; name: string; logo: TrimmedLogo | null }

// What stands for the game: its logo, or its name when there is none. undefined while that is unknown.
function useFace({ name, logoUrl, steamAppId }: Game): Face | undefined {
  const key = `${name}|${logoUrl ?? ''}|${steamAppId ?? ''}`
  const known = cachedLogo({ logoUrl, steamAppId })
  const [loaded, setLoaded] = useState('')
  useEffect(() => {
    if (cachedLogo({ logoUrl, steamAppId }) !== undefined) return
    let active = true
    void loadTrimmedLogo({ logoUrl, steamAppId }).then(() => active && setLoaded(key))
    return () => {
      active = false
    }
  }, [key, logoUrl, steamAppId])
  return known === undefined && loaded !== key ? undefined : { key, name, logo: known ?? null }
}

function Mark({ face: { logo, name } }: { face: Face }) {
  if (logo)
    return (
      <img
        src={logo.src}
        width={logo.width}
        height={logo.height}
        alt=""
        className="home-logo-img"
        style={{ '--ratio': logo.width / logo.height } as CSSProperties}
        draggable={false}
      />
    )
  return (
    <span className="home-title-fallback" data-long={name.length > 28 || undefined}>
      {name}
      <i aria-hidden />
    </span>
  )
}

function Logo({ game }: { game: Game }) {
  const face = useFace(game)
  return (
    <h1 className="home-logo-box" aria-label={game.name}>
      <Swap as="span" className="home-logo" id={face?.key}>
        {face && <Mark face={face} />}
      </Swap>
    </h1>
  )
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

      <Logo game={game} />

      <div className="home-meta home-swaps">
        <Swap id={game.id} className="home-swap home-facts">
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
