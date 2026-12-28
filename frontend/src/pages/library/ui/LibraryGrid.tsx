import { Pin } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import { Link } from 'react-router'
import { canPlay, useGameIntent } from '@/entities/game'
import type { Game } from '@/shared/api/types'
import { usePad } from '@/shared/pad/bindings'
import { PLAY_ASK } from '@/features/play'
import { useNavigate } from 'react-router'
import { FlipList } from '@/shared/lib/flip'
import type { Collection } from '../model/useCollection'
import { Artwork, Facts, PinGame } from './Artwork'

// The longest the fade at either end gets (--reach in collection.css).
const FADE_PX = 76

function Tile({ game, shelf }: { game: Game; shelf: Collection }) {
  const intent = useGameIntent(game)
  const navigate = useNavigate()
  const resume = shelf.play?.gameId === game.id
  const playable = resume || canPlay(shelf.states.get(game.id) ?? 'open')
  const split = shelf.view === 'Split'
  const art = <Artwork game={game} shelf={shelf} shared={!split} />
  const select = () => shelf.select(game.id)
  const current = shelf.current === game
  return (
    <li className="relative min-w-0" data-flip={game.id} data-selected={current || undefined}>
      {split ? (
        <button
          type="button"
          aria-pressed={current}
          aria-label={game.name}
          aria-description={shelf.pins.has(game.id) ? 'Pinned' : undefined}
          title={game.name}
          data-pad-landing={current || undefined}
          onFocus={select}
          data-pad-key={'cover:' + game.id}
          data-pad-action={playable ? (resume ? 'Resume' : 'Play') : ''}
          onClick={() => {
            select()
            if (playable && document.documentElement.dataset.input === 'gamepad')
              void navigate('/session/' + game.id, { state: PLAY_ASK })
          }}
        >
          {art}
          {shelf.pins.has(game.id) && (
            <span className="absolute top-1 right-1 rounded-lg bg-ground/90 p-1 text-ember" aria-hidden>
              <Pin size={14} fill="currentColor" />
            </span>
          )}
        </button>
      ) : (
        <>
          <Link
            state={{ fromCollection: true }}
            to={'/game/' + game.id}
            data-pad-key={'cover:' + game.id}
            data-pad-action="Open game"
            data-pad-landing={current || undefined}
            {...intent}
            onFocus={() => {
              select()
              intent.onFocus()
            }}
            onPointerEnter={() => {
              if (document.documentElement.dataset.input !== 'gamepad') select()
              intent.onPointerEnter()
            }}
            onClick={select}
            title={game.name}
          >
            {art}
            <h3 className="mt-2 truncate font-bold">{game.name}</h3>
            <Facts game={game} short />
          </Link>
          <PinGame game={game} shelf={shelf} />
        </>
      )}
    </li>
  )
}

export function LibraryGrid({ shelf, title }: { shelf: Collection; title: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const split = shelf.view === 'Split'
  const selected = shelf.current
  usePad(ref, selected ? { r3: () => shelf.toggle(selected.id) } : null, {
    focused: true,
    hints: { r3: selected && shelf.pins.has(selected.id) ? 'Unpin' : 'Pin' },
  })
  useLayoutEffect(() => {
    const box = ref.current!
    // Measure both ends again after filtering or rotating, even when no scroll event fires.
    const update = () => {
      const horizontal = box.scrollWidth > box.clientWidth && box.scrollHeight <= box.clientHeight
      const offset = horizontal ? box.scrollLeft : box.scrollTop
      const range = horizontal ? box.scrollWidth - box.clientWidth : box.scrollHeight - box.clientHeight
      // Past the fade nothing changes, so between the ends a scroll writes nothing new.
      const within = (px: number) => Math.max(0, Math.min(FADE_PX, px)) + 'px'
      box.style.setProperty('--leading', within(offset))
      box.style.setProperty('--trailing', within(range - offset))
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(box)
    observer.observe(box.querySelector('.lib-covers')!)
    box.addEventListener('scroll', update, { passive: true })
    return () => {
      observer.disconnect()
      box.removeEventListener('scroll', update)
    }
  }, [])
  // Keep the list mounted across ownership changes. FLIP needs both the old and new positions.
  const { games } = shelf
  // Bring the same cover back into view when switching between layouts.
  useLayoutEffect(() => {
    ref.current?.querySelector('[data-selected]')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
  }, [split, shelf.density, shelf.pins])
  return (
    <div ref={ref} className="lib-scroll lib-grid" data-pad-zone data-pad-scroll data-density={shelf.density}>
      <section aria-label={title}>
        <FlipList flipKey={games.map((g) => g.id).join() + shelf.density} className="lib-covers dim-unfocused">
          {games.map((game) => (
            <Tile key={game.id} game={game} shelf={shelf} />
          ))}
        </FlipList>
      </section>
    </div>
  )
}
