import { ChevronLeft, ChevronRight, ImageOff, Lock } from 'lucide-react'
import { useState } from 'react'
import { canPlay, useGameIntent } from '@/entities/game'
import { sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import type { GamePlayState } from '../model/homeCatalog'

interface GameShelfProps {
  games: Game[]
  selectedId: string
  activeGameId?: string
  states: Map<string, GamePlayState>
  pageSize: number
  onSelect: (id: string) => void
  // The pointer or the focus is on a cover: it may be the next one chosen.
  onAhead: (game: Game) => void
}

const TITLE = 'Quick Jump'

function ShelfCover({
  game,
  selected,
  live,
  locked,
  onSelect,
  onAhead,
}: {
  game: Game
  selected: boolean
  live: boolean
  locked: boolean
  onSelect: () => void
  onAhead: () => void
}) {
  const [broken, setBroken] = useState('')
  const intent = useGameIntent(game)

  return (
    <button
      type="button"
      data-pad-item
      aria-pressed={selected}
      aria-label={game.name}
      title={game.name}
      className="home-cover"
      data-locked={locked || undefined}
      onClick={onSelect}
      {...intent}
      onPointerEnter={() => {
        intent.onPointerEnter()
        onAhead()
      }}
      onFocus={() => {
        intent.onFocus()
        onAhead()
      }}
    >
      <span className="home-cover-art">
        {game.posterUrl && broken !== game.posterUrl ? (
          <img
            src={sized(game.posterUrl, 'cover_big_2x')}
            alt=""
            draggable={false}
            onError={() => setBroken(game.posterUrl)}
          />
        ) : (
          <span className="grid h-full place-content-center justify-items-center gap-1.5 p-2 text-center text-xs font-bold text-muted">
            <ImageOff className="size-[1.4em]" aria-hidden />
            <span className="line-clamp-2">{game.name}</span>
          </span>
        )}
        {live && <span className="home-cover-live" aria-label="Active session" />}
        {locked && (
          <span className="home-cover-lock" aria-label="Locked">
            <Lock aria-hidden />
          </span>
        )}
      </span>
    </button>
  )
}

// The row always shows the chosen game, the one the rest of the page is about: turning to other games
// chooses the first of them.
export function GameShelf({ games, selectedId, activeGameId, states, pageSize, onSelect, onAhead }: GameShelfProps) {
  if (games.length === 0) return null

  const chosen = Math.max(
    0,
    games.findIndex((game) => game.id === selectedId),
  )
  const start = chosen - (chosen % pageSize)
  const slice = games.slice(start, start + pageSize)
  const before = games[start - pageSize]
  const after = games[start + pageSize]

  return (
    <section className="home-shelf" aria-label={TITLE}>
      <div className="home-shelf-head">
        <h2>{TITLE}</h2>
        {(before || after) && (
          <div className="home-shelf-nav">
            <button
              type="button"
              data-pad-item
              className="home-page-btn tap-44"
              aria-label="Previous games"
              disabled={!before}
              onClick={() => before && onSelect(before.id)}
            >
              <ChevronLeft aria-hidden />
            </button>
            <button
              type="button"
              data-pad-item
              className="home-page-btn tap-44"
              aria-label="Next games"
              disabled={!after}
              onClick={() => after && onSelect(after.id)}
            >
              <ChevronRight aria-hidden />
            </button>
          </div>
        )}
      </div>

      <div className="home-covers" role="group" aria-label={TITLE}>
        {slice.map((game) => {
          const live = activeGameId === game.id
          const locked = !canPlay(states.get(game.id) ?? 'open') && !live
          return (
            <ShelfCover
              key={game.id}
              game={game}
              selected={game.id === selectedId}
              live={live}
              locked={locked}
              onSelect={() => onSelect(game.id)}
              onAhead={() => onAhead(game)}
            />
          )
        })}
      </div>
    </section>
  )
}
