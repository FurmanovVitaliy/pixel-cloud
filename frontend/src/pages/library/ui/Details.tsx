import { useLayoutEffect, useRef } from 'react'
import { activityFor, ageTag, ProgressScale, ago, completionHours, playDuration, useStats } from '@/entities/game'
import type { SteamLibrary } from '@/shared/api/types'
import { Panel } from '@/shared/ui/Panel'
import { RollText } from '@/shared/ui/RollText'
import { AuthTitle } from '@/widgets/auth-scene'
import type { Collection } from '../model/useCollection'
import { Achievements } from './Achievements'
import { Actions, Artwork, Facts } from './Artwork'
import { Gallery } from './Gallery'
import './details.css'

// The Split pane is one stack of full-width rows. A fact is told once:
// all of them stand in the last row. A phone has no room for it, so there the facts about the game
// itself (data-about) go in a line under the name instead; details.css shows one or the other.
export function Details({ shelf, steam }: { shelf: Collection; steam?: SteamLibrary }) {
  const game = shelf.current!
  const pane = useRef<HTMLDivElement>(null)
  // The pane stays when the game changes, and only what differs is drawn anew. It opens at its top.
  useLayoutEffect(() => {
    if (pane.current) pane.current.scrollTop = 0
  }, [game.id])
  const stats = useStats().data
  const last = stats?.last?.gameId === game.id ? stats.last : undefined
  const cloudTime = stats?.gamePlayedMs?.[game.id]
  const activity = steam?.playtime?.[game.id]
  const { playedMs } = activityFor(game, stats, steam)
  const hours = completionHours(game)
  const personal = game.steamAppId && shelf.states.get(game.id) === 'owned'
  // The time scale already names the total. The sources stand apart only when there are two.
  const totals = !hours || (!!cloudTime && !!activity?.playedMs)
  const sameStudio = game.developer === game.publisher
  const steamLast = activity?.lastPlayedAt
  // Each fact has a place of its own, kept when the game has none, so nothing changes columns from
  // game to game: [place, label, value, whether it is about the game itself].
  const places: [string, string, string | number | false | null | undefined, boolean?][] = [
    ['rating', 'Rating', game.rating > 0 && (game.rating / 10).toFixed(1), true],
    ['released', 'Released', [game.releaseDate, ageTag(game)].filter(Boolean).join(' · '), true],
    ['genre', 'Genre', game.genres?.join(', '), true],
    ['platform', 'Platform', game.steamAppId ? 'Steam' : game.platform, true],
    ['developer', sameStudio ? 'Developer & publisher' : 'Developer', game.developer],
    ['publisher', 'Publisher', !sameStudio && game.publisher],
    last
      ? ['last', 'Last session', playDuration(last.playedMs, true) + ' · ' + ago(last.endedAt)]
      : ['last', 'Last played on Steam', steamLast && ago(steamLast)],
  ]
  // These few are rare enough to take a row of their own only when they are there.
  const extra: typeof places = [
    ['cloud', 'PixelCloud playtime', totals && cloudTime && playDuration(cloudTime, true)],
    ['steam', 'Steam playtime', totals && activity?.playedMs && playDuration(activity.playedMs, true)],
    ['steam-last', 'Last played on Steam', last && steamLast && ago(steamLast)],
  ]
  const facts = [...places, ...extra.filter(([, , value]) => value)]
  return (
    <article className="lib-details">
      <div ref={pane} className="lib-info" data-pad-scroll>
        <header>
          <Artwork game={game} shelf={shelf} shared fade />
          <div className="lib-name">
            <div aria-live="polite" className="auth-heading" title={game.name}>
              <AuthTitle key={game.id} title={game.name} fit />
            </div>
            <Facts key={game.id} game={game} full />
          </div>
          <Actions game={game} shelf={shelf} />
        </header>
        {game.summary && (
          <Panel
            className="lib-synopsis"
            label="Read full overview"
            title={game.name}
            trigger={<RollText text={game.summary} block />}
          >
            <p>{game.summary}</p>
          </Panel>
        )}
        <Gallery game={game} />
        {hours && <ProgressScale gameName={game.name} progress={{ hours, playedMs }} />}
        {facts.some(([, , value]) => value) && (
          <dl className="lib-about">
            {facts.map(([place, label, value, about]) => (
              <div key={place} data-fact={place} data-about={about} aria-hidden={!value || undefined}>
                <dt>
                  <RollText text={value ? label : ''} />
                </dt>
                <dd>
                  <RollText text={value ? String(value) : ''} />
                </dd>
              </div>
            ))}
          </dl>
        )}
        {!!personal && steam?.achievementsSupported && <Achievements gameId={game.id} />}
      </div>
    </article>
  )
}
