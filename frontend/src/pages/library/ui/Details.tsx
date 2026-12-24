import { Hourglass } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import { activityFor, ageTag, ProgressScale, ago, completionHours, useStats } from '@/entities/game'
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
  const { data: stats, isPending } = useStats()
  const { playedMs, lastPlayedAt } = activityFor(game, stats, steam)
  const state = shelf.states.get(game.id) ?? 'open'
  // Steam tells no history of an account it was not asked about, and no day for the oldest games.
  const silent = playedMs > 0 || (steam && (!steam.linked || !steam.visible || steam.unavailable))
  // Every fact has a place of its own and keeps it: what no catalog knows is said to be unknown.
  // [place, label, value, whether it is about the game itself].
  const facts: [string, string, string | number | false | null | undefined, boolean?][] = [
    ['rating', 'Rating', game.rating > 0 && (game.rating / 10).toFixed(1), true],
    ['released', 'Released', [game.releaseDate, ageTag(game)].filter(Boolean).join(' · '), true],
    ['genre', 'Genre', game.genres?.join(', '), true],
    ['platform', 'Platform', game.steamAppId ? 'Steam' : game.platform, true],
    ['developer', 'Developer', game.developer],
    ['publisher', 'Publisher', game.publisher],
    // The later of the two: Steam counts the sessions played through PixelCloud too.
    ['last', 'Last played', lastPlayedAt ? ago(lastPlayedAt) : isPending ? ' ' : !silent && 'Never'],
  ]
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
        <div className="lib-progress">
          <ProgressScale
            gameName={game.name}
            progress={{ hours: completionHours(game), playedMs }}
            icon={<Hourglass aria-hidden className="text-ember" size={16} />}
          />
          {steam?.achievementsSupported && <Achievements gameId={game.id} state={state} />}
        </div>
        <dl className="lib-about">
          {facts.map(([place, label, value, about]) => (
            <div key={place} data-fact={place} data-about={about} data-unknown={!value || undefined}>
              <dt>{label}</dt>
              <dd>
                <RollText text={String(value || 'Unknown')} />
              </dd>
            </div>
          ))}
        </dl>
      </div>
    </article>
  )
}
