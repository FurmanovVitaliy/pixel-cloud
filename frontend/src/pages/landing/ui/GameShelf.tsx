import { ChevronLeft, ChevronRight, ImageOff, Lock, Pin } from 'lucide-react'
import { useState, type RefObject } from 'react'
import { canPlay, useGameIntent } from '@/entities/game'
import { sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import type { GamePlayState, ShelfKind } from '../model/homeCatalog'

interface GameShelfProps {
  games: Game[]
  kind: ShelfKind
  selectedId: string
  activeGameId?: string
  pinnedIds: Set<string>
  states: Map<string, GamePlayState>
  page: number
  pageSize: number
  onPage: (next: number) => void
  onSelect: (id: string) => void
  coversRef: RefObject<HTMLDivElement | null>
}

const TITLES: Record<ShelfKind, string> = {
  'pinned-recent': 'Pinned & recent',
  pinned: 'Pinned',
  recent: 'Recently played',
}

function ShelfCover({
  game,
  selected,
  pinned,
  live,
  locked,
  onSelect,
}: {
  game: Game
  selected: boolean
  pinned: boolean
  live: boolean
  locked: boolean
  onSelect: () => void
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
            <ImageOff size={18} aria-hidden />
            <span className="line-clamp-2">{game.name}</span>
          </span>
        )}
        {live && <span className="home-cover-live" aria-label="Active session" />}
        {locked && (
          <span className="home-cover-badge home-cover-lock" aria-label="Locked">
            <Lock size={13} aria-hidden />
          </span>
        )}
        {pinned && (
          <span className="home-cover-badge home-cover-pin" aria-label="Pinned">
            <Pin size={12} fill="currentColor" aria-hidden />
          </span>
        )}
      </span>
    </button>
  )
}

export function GameShelf({
  games,
  kind,
  selectedId,
  activeGameId,
  pinnedIds,
  states,
  page,
  pageSize,
  onPage,
  onSelect,
  coversRef,
}: GameShelfProps) {
  if (games.length === 0) return null

  const totalPages = Math.max(1, Math.ceil(games.length / pageSize))
  const safePage = Math.min(page, totalPages - 1)
  const start = games.length > pageSize ? Math.min(safePage * pageSize, games.length - pageSize) : safePage * pageSize
  const slice = games.slice(start, start + pageSize)
  const canPrev = safePage > 0
  const canNext = safePage < totalPages - 1

  return (
    <section className="home-shelf" aria-label={TITLES[kind]}>
      <div className="home-shelf-head">
        <h2>{TITLES[kind]}</h2>
        {totalPages > 1 && (
          <div className="home-shelf-nav">
            <button
              type="button"
              data-pad-item
              className="home-page-btn tap-44"
              aria-label="Previous games"
              disabled={!canPrev}
              onClick={() => onPage(safePage - 1)}
            >
              <ChevronLeft size={16} aria-hidden />
            </button>
            <button
              type="button"
              data-pad-item
              className="home-page-btn tap-44"
              aria-label="Next games"
              disabled={!canNext}
              onClick={() => onPage(safePage + 1)}
            >
              <ChevronRight size={16} aria-hidden />
            </button>
          </div>
        )}
      </div>

      <div ref={coversRef} className="home-covers" role="group" aria-label={TITLES[kind]}>
        {slice.map((game) => {
          const live = activeGameId === game.id
          const locked = !canPlay(states.get(game.id) ?? 'open') && !live
          return (
            <ShelfCover
              key={game.id}
              game={game}
              selected={game.id === selectedId}
              pinned={pinnedIds.has(game.id)}
              live={live}
              locked={locked}
              onSelect={() => onSelect(game.id)}
            />
          )
        })}
      </div>
    </section>
  )
}
