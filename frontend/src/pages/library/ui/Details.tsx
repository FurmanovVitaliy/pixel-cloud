import { ChevronDown } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { activityFor, ProgressScale, ageTag, ago, completionHours, playDuration, useStats } from '@/entities/game'
import { sized } from '@/shared/api/games'
import type { Game, SteamLibrary } from '@/shared/api/types'
import { Panel } from '@/shared/ui/Panel'
import { AuthTitle } from '@/widgets/auth-scene'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'
import type { Collection } from '../model/useCollection'
import { Actions, Artwork, Facts } from './Artwork'
import { Achievements } from './Achievements'
import './details.css'

function Gallery({ game }: { game: Game }) {
  const shots = game.screenshots?.map((s) => sized(s, 'screenshot_huge')) ?? []
  if (!shots.length) return null
  return (
    <section aria-label="Screenshots" className="lib-shots">
      {shots.slice(0, 4).map((src, i) => (
        <Panel
          key={src}
          className="relative overflow-hidden"
          title={game.name}
          trigger={
            <>
              <img
                className="aspect-video w-full object-cover"
                src={sized(src, 'screenshot_med')}
                alt={'Open screenshot ' + (i + 1)}
              />
              {i === 3 && shots.length > 4 && (
                <span className="absolute inset-0 grid place-items-center bg-ground/70 font-bold">
                  +{shots.length - 3}
                </span>
              )}
            </>
          }
        >
          <ScreenshotCarousel images={[...shots.slice(i), ...shots.slice(0, i)]} title={game.name} />
        </Panel>
      ))}
    </section>
  )
}

function Specs({ game, compact, history }: { game: Game; compact: boolean; history?: ReactNode }) {
  const fields = [
    ['Developer', game.developer],
    ['Publisher', game.publisher],
    ['Released', game.releaseDate],
    ['Genre', game.genres?.join(', ')],
  ].filter(([, value]) => value)
  if (!fields.length && !history) return null
  return (
    <details
      className="lib-specs"
      open={!compact}
      onToggle={(e) => {
        if (e.currentTarget.open && compact) e.currentTarget.scrollIntoView?.({ block: 'nearest' })
      }}
    >
      <summary>
        <h2>Details</h2>
        <ChevronDown size={16} aria-hidden />
      </summary>
      <dl>
        {fields.map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
        {history}
      </dl>
    </details>
  )
}

export function Details({ shelf, steam }: { shelf: Collection; steam?: SteamLibrary }) {
  const game = shelf.current!
  const stats = useStats().data
  const last = stats?.last
  const cloudTime = stats?.gamePlayedMs?.[game.id]
  const activity = steam?.playtime?.[game.id]
  const { playedMs } = activityFor(game, stats, steam)
  const hours = completionHours(game)
  const personal = game.steamAppId && shelf.states.get(game.id) === 'owned'
  const pane = useRef<HTMLElement>(null)
  const [compact, setCompact] = useState(false)
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry!.contentRect
      setCompact(width < 565 || height < 462)
    })
    observer.observe(pane.current!)
    return () => observer.disconnect()
  }, [])
  const history = (last?.gameId === game.id || !!cloudTime || !!activity?.playedMs || activity?.lastPlayedAt) && (
    <>
      {last?.gameId === game.id && (
        <div>
          <dt>Last session</dt>
          <dd>
            {playDuration(last.playedMs, true)} · {ago(last.endedAt)}
          </dd>
        </div>
      )}
      {!!cloudTime && (
        <div>
          <dt>PixelCloud playtime</dt>
          <dd>{playDuration(cloudTime, true)}</dd>
        </div>
      )}
      {!!activity?.playedMs && (
        <div>
          <dt>Steam playtime</dt>
          <dd>{playDuration(activity.playedMs, true)}</dd>
        </div>
      )}
      {activity?.lastPlayedAt && (
        <div>
          <dt>Last played on Steam</dt>
          <dd>{ago(activity.lastPlayedAt)}</dd>
        </div>
      )}
    </>
  )
  return (
    <article ref={pane} className="lib-details">
      <div className="lib-info" data-pad-scroll>
        <header>
          <Artwork game={game} shelf={shelf} shared />
          <div className="min-w-0">
            <div aria-live="polite" className="auth-heading" title={game.name}>
              <AuthTitle title={game.name} />
            </div>
            <Facts game={game} age={ageTag(game)} />
          </div>
          <Actions game={game} shelf={shelf} />
        </header>
        <Gallery game={game} />
        {game.summary && (
          <Panel
            className="lib-synopsis"
            label="Read full overview"
            title={game.name}
            trigger={<span>{game.summary}</span>}
          >
            <p>{game.summary}</p>
          </Panel>
        )}
        <div className="lib-insights">
          <div className="lib-personal">
            {hours && <ProgressScale gameName={game.name} progress={{ hours, playedMs }} />}
            {!compact && history && <dl className="lib-history">{history}</dl>}
            {!!personal && steam?.achievementsSupported && <Achievements gameId={game.id} />}
          </div>
          <Specs game={game} compact={compact} history={compact && history} />
        </div>
      </div>
    </article>
  )
}
