import { Clock3, Star } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { Game } from '@/shared/api/types'
import { formatPlaytime, formatRelativeDate, type GameActivity } from '../model/homeCatalog'
import { cachedLogo, loadTrimmedLogo, type TrimmedLogo } from '../model/logoTrim'

interface GameLogoProps {
  game: Game
  eyebrow: string
  liveLabel?: string
  activity: GameActivity
}

type LogoState = {
  key: string
  status: 'loading' | 'ready' | 'missing'
  logo: TrimmedLogo | null
}

function sourceKey(logoUrl?: string, appId?: number) {
  return `${logoUrl ?? ''}|${appId ?? ''}`
}

function initialLogoState(logoUrl?: string, appId?: number): LogoState {
  const key = sourceKey(logoUrl, appId)
  if (!logoUrl && !appId) return { key, status: 'missing', logo: null }
  const hit = cachedLogo({ logoUrl, steamAppId: appId })
  if (hit === undefined) return { key, status: 'loading', logo: null }
  return hit ? { key, status: 'ready', logo: hit } : { key, status: 'missing', logo: null }
}

export function GameLogo({ game, eyebrow, liveLabel, activity }: GameLogoProps) {
  const logoUrl = game.logoUrl
  const appId = game.steamAppId
  const key = sourceKey(logoUrl, appId)
  const [state, setState] = useState<LogoState>(() => initialLogoState(logoUrl, appId))

  if (state.key !== key) {
    setState(initialLogoState(logoUrl, appId))
  }

  useEffect(() => {
    if ((!logoUrl && !appId) || cachedLogo({ logoUrl, steamAppId: appId }) !== undefined) return
    let active = true
    void loadTrimmedLogo({ logoUrl, steamAppId: appId }).then((logo) => {
      if (!active) return
      setState(logo ? { key, status: 'ready', logo } : { key, status: 'missing', logo: null })
    })
    return () => {
      active = false
    }
  }, [key, logoUrl, appId])

  const facts = [game.genres?.[0], game.releaseDate || null, game.steamAppId ? 'Steam' : game.platform]
    .filter(Boolean)
    .join(' · ')

  const hasPlaytime = activity.playedMs > 0
  const hasLastPlayed = Boolean(activity.lastPlayedAt)

  return (
    <header className="home-spotlight">
      <div className="home-eyebrow">
        <span className="home-eyebrow-rule" aria-hidden />
        {liveLabel && <span className="home-eyebrow-dot" aria-hidden />}
        <span>{eyebrow}</span>
      </div>

      <h1 className="home-logo-box">
        {state.status === 'ready' && state.logo ? (
          <img
            key={state.logo.src}
            src={state.logo.src}
            width={state.logo.width}
            height={state.logo.height}
            alt={game.name}
            className="home-logo-img"
            data-dark-logo={state.logo.dark || undefined}
            draggable={false}
          />
        ) : state.status === 'loading' ? (
          <span className="sr-only">{game.name}</span>
        ) : (
          <span className="home-title-fallback">
            {game.name}
            <i aria-hidden />
          </span>
        )}
      </h1>

      <div className="home-meta">
        {liveLabel ? (
          <>
            <Clock3 size={15} className="shrink-0 text-ember" aria-hidden />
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
            <Clock3 size={15} className="shrink-0 text-faint" aria-hidden />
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
                <Star size={14} className="fill-ember text-ember" aria-hidden />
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
      </div>
    </header>
  )
}
