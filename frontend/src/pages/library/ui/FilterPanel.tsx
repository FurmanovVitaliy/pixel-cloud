import { Star } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { nextYearBounds, SORTS, STAR_COUNTS } from '@/entities/game'
import { PadHint } from '@/shared/pad/PadHint'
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
  useEffect(() => {
    const edge = (e: Event) => {
      if (tv && (e as CustomEvent).detail === 'right') {
        e.preventDefault()
        close()
      }
    }
    const pad = (e: Event) => {
      const b = (e as CustomEvent).detail
      if (b === 'x') clearFilters()
      if (b === 'y') close()
    }
    window.addEventListener('pad:button', pad)
    window.addEventListener('pad:edge', edge)
    return () => {
      window.removeEventListener('pad:button', pad)
      window.removeEventListener('pad:edge', edge)
    }
  })
  useEffect(() => {
    if (tv) body.current?.querySelector<HTMLElement>('[aria-pressed=true]')?.focus()
  }, [tv])
  return (
    <div ref={body} className="library-settings">
      {tv && (
        <fieldset>
          <legend>Sort by</legend>
          <div className="library-choice">
            {SORTS.map(({ key, label }) => (
              <button key={key} aria-pressed={key === sort} onClick={() => pickSort(key)}>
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
        <button className="lib-tool" disabled={!filterCount} onClick={clearFilters}>
          Clear
          <PadHint label="X" />
        </button>
        <button className="auth-submit lib-show" onClick={close}>
          Show {shown} {shown === 1 ? 'game' : 'games'} <PadHint label="Y" />
        </button>
      </div>
    </div>
  )
}
