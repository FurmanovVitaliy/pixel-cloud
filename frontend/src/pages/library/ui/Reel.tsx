import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { usePictureAccent } from '@/entities/game'
import { sized } from '@/shared/api/games'
import { useSwipe } from '@/shared/lib/useSwipe'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { AuthTitle } from '@/widgets/auth-scene'
import type { Collection } from '../model/useCollection'
import { Actions, Artwork, Facts } from './Artwork'
import { overlayOpen } from '@/shared/lib/overlay'

export function Reel({ shelf }: { shelf: Collection }) {
  const { games, index, select } = shelf
  const game = games[index]!
  const length = games.length
  const ticks = Math.min(13, length)
  const at = (step: number) => games[(index + step + length) % length]!
  // The smallest cover: nothing else asks for that size.
  const small = (step: number) => at(step).posterUrl && sized(at(step).posterUrl, 'cover_small')
  usePictureAccent(small(0), [small(1), small(-1)])
  // The slot number keeps neighbours in motion across the wrap, even with just three games.
  const [slot, setSlot] = useState(0)
  const move = (step: number) => {
    if (length === 1) return
    setSlot((n) => n + step)
    select(at(step).id)
  }
  const rail = useRef<HTMLDivElement>(null)
  const swipe = useSwipe({
    onMove: (dx) => rail.current?.style.setProperty('--drag', Math.max(-100, Math.min(100, dx)) + 'px'),
    onEnd: (dx, v) => {
      rail.current?.style.removeProperty('--drag')
      if (Math.abs(dx) > 45 || Math.abs(v) > 0.4) move(dx < 0 ? 1 : -1)
    },
  })
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (
        e.defaultPrevented ||
        e.metaKey ||
        e.ctrlKey ||
        e.altKey ||
        e.target instanceof HTMLInputElement ||
        overlayOpen()
      )
        return
      if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
        e.preventDefault()
        move(e.key === 'ArrowRight' ? 1 : -1)
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  })
  const before = Math.min(4, Math.floor((length - 1) / 2))
  const after = Math.min(4, length - 1 - before)
  return (
    <section className="lib-reel" aria-label="Game carousel">
      <div className="lib-stage">
        <div className="lib-rail" ref={rail} {...swipe}>
          {Array.from({ length: before + after + 1 }, (_, i) => {
            const offset = i - before
            const item = at(offset)
            const d = Math.abs(offset)
            const side = Math.sign(offset)
            const style = {
              zIndex: 5 - d,
              transform: `translateX(${side * [0, 86, 151, 202, 245][d]!}%) perspective(900px) rotateY(${-side * Math.min(d * 23, 40)}deg) scale(${1 - d * 0.116})`,
              filter: 'brightness(' + [1, 0.86, 0.64, 0.4, 0.25][d] + ')',
              visibility: d === 4 ? ('hidden' as const) : undefined,
            }
            return (
              <Link
                key={item.id + ':' + (slot + offset)}
                tabIndex={-1}
                aria-current={offset === 0 || undefined}
                aria-label={item.name}
                title={item.name}
                style={style}
                to={'/game/' + item.id}
                draggable={false}
                onClick={(event) => {
                  if (offset) {
                    event.preventDefault()
                    move(offset)
                  }
                }}
              >
                <Artwork game={item} shelf={shelf} shared />
              </Link>
            )
          })}
        </div>
      </div>
      <div className="lib-caption">
        {length > 1 && (
          <div className="lib-step tabular">
            <button type="button" aria-label="Previous game" onClick={() => move(-1)}>
              <PixelArrow back />
            </button>
            {String(index + 1).padStart(2, '0')}
            <svg width={8 * ticks - 4} height="6" aria-hidden>
              <path d="M0 3H100" stroke="currentColor" opacity=".35" strokeWidth="4" strokeDasharray="4 4" />
              <rect x={Math.round((index * (ticks - 1)) / (length - 1)) * 8} width="4" height="6" fill="currentColor" />
            </svg>
            <span className="text-muted">{String(length).padStart(2, '0')}</span>
            <button type="button" aria-label="Next game" onClick={() => move(1)}>
              <span className="rotate-180">
                <PixelArrow back />
              </span>
            </button>
          </div>
        )}
        <div aria-live="polite" className="auth-heading" title={game.name}>
          <AuthTitle key={game.id} title={game.name} fit />
        </div>
        <Facts game={game} />
        <Actions game={game} shelf={shelf} />
      </div>
    </section>
  )
}
