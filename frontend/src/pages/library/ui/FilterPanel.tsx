import { Star } from 'lucide-react'
import { useRef } from 'react'
import { nextYearBounds, SORTS, STAR_COUNTS } from '@/entities/game'
import { usePad } from '@/shared/pad/bindings'
import { Toggle, chipClass } from '@/shared/ui'
import type { useLibraryFilters } from '../model/useLibraryFilters'

export function FilterPanel({
  filters,
  genres,
  years,
  starCounts,
  shown,
  close,
  tv,
}: {
  filters: ReturnType<typeof useLibraryFilters>
  genres: string[]
  years: number[]
  starCounts: number[]
  shown: number
  close: () => void
  tv: boolean
}) {
  const {
    picked,
    pickedStars,
    from,
    to,
    toggleGenre,
    toggleStars,
    setYears,
    clearFilters,
    sort,
    pickSort,
    filterCount,
  } = filters
  const body = useRef<HTMLDivElement>(null)
  // On a TV the window came from the left edge: a push past its right one puts it back.
  usePad(
    body,
    { x: filterCount ? clearFilters : undefined, y: close, edgeRight: tv ? close : undefined },
    { hints: { x: 'Clear', y: 'Show games' } },
  )
  return (
    <div ref={body} className="library-settings">
      {tv && (
        <fieldset>
          <legend>Sort by</legend>
          <div className="library-choice">
            {SORTS.map(({ key, label }) => (
              <button
                key={key}
                aria-pressed={key === sort}
                data-pad-landing={key === sort || undefined}
                onClick={() => pickSort(key)}
              >
                {label}
              </button>
            ))}
          </div>
        </fieldset>
      )}
      {genres.length > 0 && (
        <fieldset>
          <legend>Categories</legend>
          <div className="flex flex-wrap gap-2">
            {genres.map((g) => (
              <Toggle key={g} on={picked.includes(g)} onToggle={() => toggleGenre(g)}>
                {g}
              </Toggle>
            ))}
          </div>
        </fieldset>
      )}
      <fieldset>
        <legend>Rating</legend>
        <div className="flex flex-wrap gap-2">
          {STAR_COUNTS.map((n, i) => (
            <Toggle
              key={n}
              on={pickedStars.includes(n)}
              onToggle={() => toggleStars(n)}
              disabled={!starCounts[i] && !pickedStars.includes(n)}
              label={n + ' of 5 stars'}
            >
              <Star className="size-4 fill-ember text-ember" aria-hidden />
              {n} <span className="text-muted">({starCounts[i]})</span>
            </Toggle>
          ))}
        </div>
      </fieldset>
      {years.length > 0 && (
        <fieldset>
          <legend>Release year</legend>
          <div className="flex flex-wrap gap-2">
            <button
              aria-pressed={!from && !to}
              className={chipClass(!from && !to)}
              onClick={() => setYears(null, null)}
            >
              Any
            </button>
            {years.map((year) => {
              const on = !!(from || to) && (!from || year >= from) && (!to || year <= to)
              return (
                <button
                  key={year}
                  aria-pressed={on}
                  className={chipClass(on)}
                  onClick={() => {
                    const next = nextYearBounds(from, to, year)
                    setYears(next.from, next.to)
                  }}
                >
                  {year}
                </button>
              )
            })}
          </div>
        </fieldset>
      )}
      <div className="sticky bottom-0 flex items-center justify-center gap-3 bg-ground py-1">
        <button data-pad-skip className="lib-tool" disabled={!filterCount} onClick={clearFilters}>
          Clear
        </button>
        <button data-pad-skip className="auth-submit lib-show" onClick={close}>
          Show {shown} {shown === 1 ? 'game' : 'games'}
        </button>
      </div>
    </div>
  )
}
