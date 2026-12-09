import { Check, Star, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { nextYearBounds, STAR_COUNTS } from '../lib/library'
import { onTvApp } from '../tvApp'
import { Button } from './ui'

// How many genres show before "Show all": a large library has dozens.
const FIRST_GENRES = 12

export interface FilterPanelProps {
  open: boolean
  onClose: () => void
  genres: string[]
  years: number[]
  picked: string[]
  // Games per star count, in the order of STAR_COUNTS.
  starCounts: number[]
  pickedStars: number[]
  from: number | null
  to: number | null
  onToggleGenre: (genre: string) => void
  onToggleStars: (stars: number) => void
  onYears: (from: number | null, to: number | null) => void
  onClear: () => void
  shown: number
  // The TV app has no Sort list beside the search: the order is picked here, first.
  sort?: { value: string; options: { value: string; label: string }[]; onChange: (value: string) => void }
}

const NARROW = '(max-width: 1024px), (pointer: coarse) and (max-width: 1199px)'

// The sheet opens part way up the screen and is dragged to its full height, or grows there by
// itself when a scroll or a gamepad's focus goes past what is shown. Dragged low, it closes.
const PEEK = 0.55
const FULL = 0.85
const OUT_MS = 260

// FilterPanel: categories, rating, release years, opened by
// the Filters button. On the TV it is one column of check rows slid in from the left, sort first.
// Everywhere else the same groups are toggle chips in a window only as tall as its rows:
// a bottom sheet on a phone and a tablet, a short panel under the toolbar on a desktop.
// Years are chips too — a year menu inside this panel is cut off by the panel. Only the body scrolls.
export function FilterPanel(p: FilterPanelProps) {
  const [allGenres, setAllGenres] = useState(false)
  const [narrow] = useState(() => window.matchMedia(NARROW).matches)
  // The TV keeps the column of rows. Every other screen uses the chip window.
  const tv = onTvApp()
  const genres = allGenres ? p.genres : p.genres.slice(0, FIRST_GENRES)
  // A picked genre stays in sight even when the list is cut.
  const hiddenPicked = allGenres ? [] : p.picked.filter((g) => !genres.includes(g))
  const { open, onClose } = p
  const [closing, setClosing] = useState(false)
  const [full, setFull] = useState(false)
  // The sheet's height in pixels while a finger holds it; null when it rests.
  const [drag, setDrag] = useState<number | null>(null)
  const grab = useRef<{ y: number; h: number } | null>(null)
  const sheet = useRef<HTMLElement>(null)
  const footer = useRef<HTMLDivElement>(null)

  // The panel slides out before it goes.
  const close = useCallback(() => {
    setClosing(true)
    window.setTimeout(() => {
      setClosing(false)
      setFull(false)
      onClose()
    }, OUT_MS)
  }, [onClose])

  useEffect(() => {
    if (!open) return
    const escape = (e: KeyboardEvent) => e.key === 'Escape' && close()
    document.addEventListener('keydown', escape)
    return () => document.removeEventListener('keydown', escape)
  }, [open, close])

  if (!open) return null

  const onGrab = (e: PointerEvent) => {
    if (!narrow || !sheet.current) return
    grab.current = { y: e.clientY, h: sheet.current.offsetHeight }
    e.currentTarget.setPointerCapture(e.pointerId)
  }
  const onMove = (e: PointerEvent) => {
    if (!grab.current) return
    setDrag(Math.min(window.innerHeight * FULL, Math.max(0, grab.current.h - (e.clientY - grab.current.y))))
  }
  const onLet = () => {
    if (!grab.current) return
    const h = drag ?? grab.current.h
    grab.current = null
    setDrag(null)
    const vh = window.innerHeight
    if (h < vh * PEEK * 0.6) close()
    else setFull(h > (vh * (PEEK + FULL)) / 2)
  }
  // A gamepad's focus below the shown part, or a scroll of the body, opens the sheet fully.
  const onFocus = (e: React.FocusEvent) => {
    if (!narrow || full || !footer.current) return
    if (e.target.getBoundingClientRect().bottom > footer.current.getBoundingClientRect().top) setFull(true)
  }

  const active = p.picked.length > 0 || p.pickedStars.length > 0 || p.from !== null || p.to !== null
  // The panel speaks at the page's size: small headings, 36 px rows and controls.
  const legend = 'mb-2 text-[15px] font-semibold text-ink'

  return (
    <>
      <div
        aria-hidden
        onClick={close}
        className={`fixed inset-0 z-40 bg-black/60 transition-opacity duration-[260ms] ${closing ? 'opacity-0' : 'animate-[fade-in_200ms_ease-out]'}`}
      />
      <section
        id="library-filters"
        role="dialog"
        aria-modal="true"
        aria-label={p.sort ? 'Sort and filter' : 'Filters'}
        ref={sheet}
        onFocus={onFocus}
        style={narrow ? { maxHeight: drag ?? `${(full ? FULL : PEEK) * 100}dvh` } : undefined}
        className={`@container fixed z-50 flex flex-col bg-surface shadow-[0_0_60px_-20px_rgba(0,0,0,0.8)] ${drag === null ? 'transition-[max-height,translate,opacity] duration-[320ms] ease-out-expo' : ''} ${closing ? `sheet:translate-y-full ${tv ? 'drawer:-translate-x-full' : 'drawer:opacity-0'}` : ''} sheet:inset-x-0 sheet:bottom-0 sheet:mx-auto sheet:max-w-[640px] sheet:animate-[sheet-in_380ms_var(--ease-out-expo)] sheet:rounded-t-[22px] sheet:border-t sheet:border-line ${
          tv
            ? 'drawer:inset-y-0 drawer:left-0 drawer:w-[320px] drawer:animate-[drawer-in_320ms_var(--ease-out-expo)] drawer:border-r drawer:border-line'
            : 'filter-pop drawer:top-[156px] drawer:h-auto drawer:max-h-[calc(100dvh-172px)] drawer:w-[min(32rem,calc(100vw-10rem))] drawer:rounded-[16px] drawer:border drawer:border-line drawer:animate-[menu-in_200ms_var(--ease-out-expo)]'
        }`}
      >
        <div
          onPointerDown={onGrab}
          onPointerMove={onMove}
          onPointerUp={onLet}
          onPointerCancel={onLet}
          className="relative flex shrink-0 touch-none items-center justify-between px-5 pt-3 pb-1 sheet:cursor-grab sheet:pt-5 drawer:pt-5"
        >
          <span
            aria-hidden
            className="absolute top-2 left-1/2 h-1 w-10 -translate-x-1/2 rounded-full bg-white/20 drawer:hidden"
          />
          <h2 className="font-sans text-[13px] font-semibold tracking-[0.06em] text-muted uppercase">
            {p.sort ? 'Sort & filter' : 'Filters'}
          </h2>
          <button
            type="button"
            data-pad-close
            aria-label="Close filters"
            onPointerDown={(e) => e.stopPropagation()}
            onClick={close}
            className="relative grid size-9 place-items-center rounded-[8px] text-muted hover:bg-white/8 hover:text-ink"
          >
            <X className="size-4" />
          </button>
        </div>

        <div
          onScroll={(e) => narrow && !full && e.currentTarget.scrollTop > 8 && setFull(true)}
          className="scroll-fade flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-5 pt-2"
        >
          {p.sort && (
            <fieldset>
              <legend className={legend}>Sort by</legend>
              <ul role="radiogroup" className="flex flex-col">
                {p.sort.options.map((o) => (
                  <li key={o.value}>
                    <CheckRow radio on={p.sort!.value === o.value} onToggle={() => p.sort!.onChange(o.value)}>
                      {o.label}
                    </CheckRow>
                  </li>
                ))}
              </ul>
            </fieldset>
          )}

          <fieldset>
            <legend className={legend}>Categories</legend>
            {p.genres.length === 0 ? (
              <p className="text-[13px] text-faint">The games have no genres yet.</p>
            ) : tv ? (
              // Two columns where the panel has room, three on a wide one; one in the TV drawer.
              <ul className="grid grid-cols-1 gap-x-6 @sm:grid-cols-2 @xl:grid-cols-3">
                {[...genres, ...hiddenPicked].map((g) => (
                  <li key={g}>
                    <CheckRow on={p.picked.includes(g)} onToggle={() => p.onToggleGenre(g)}>
                      {g}
                    </CheckRow>
                  </li>
                ))}
                {p.genres.length > FIRST_GENRES && (
                  <li className="col-span-full">
                    <button
                      type="button"
                      onClick={() => setAllGenres((v) => !v)}
                      className="relative mt-1 h-9 text-[13px] font-semibold text-ink underline decoration-ink/40 underline-offset-4 hover:decoration-ink"
                    >
                      {allGenres ? 'Show fewer' : `Show all ${p.genres.length}`}
                    </button>
                  </li>
                )}
              </ul>
            ) : (
              <ul className="flex flex-wrap gap-2">
                {[...genres, ...hiddenPicked].map((g) => (
                  <li key={g}>
                    <Toggle on={p.picked.includes(g)} onToggle={() => p.onToggleGenre(g)}>
                      {g}
                    </Toggle>
                  </li>
                ))}
                {p.genres.length > FIRST_GENRES && (
                  <li className="basis-full">
                    <button
                      type="button"
                      onClick={() => setAllGenres((v) => !v)}
                      className="relative mt-1 h-9 text-[13px] font-semibold text-ink underline decoration-ink/40 underline-offset-4 transition-[text-decoration-color] duration-200 hover:decoration-ink"
                    >
                      {allGenres ? 'Show fewer' : `Show all ${p.genres.length}`}
                    </button>
                  </li>
                )}
              </ul>
            )}
          </fieldset>

          <fieldset>
            <legend className={legend}>Rating</legend>
            {tv ? (
              <ul className="flex flex-col">
                {STAR_COUNTS.map((n, i) => (
                  <li key={n}>
                    <CheckRow
                      on={p.pickedStars.includes(n)}
                      onToggle={() => p.onToggleStars(n)}
                      disabled={p.starCounts[i] === 0 && !p.pickedStars.includes(n)}
                    >
                      <span className="sr-only">{n} of 5 stars</span>
                      <span aria-hidden className="flex gap-1">
                        {[1, 2, 3, 4, 5].map((s) => (
                          <Star
                            key={s}
                            className={`size-3.5 ${s <= n ? 'fill-ember text-ember' : 'fill-faint/35 text-faint/35'}`}
                          />
                        ))}
                      </span>
                      <span className="tabular ml-1 text-muted">({p.starCounts[i]})</span>
                    </CheckRow>
                  </li>
                ))}
              </ul>
            ) : (
              <ul className="flex flex-wrap gap-2">
                {STAR_COUNTS.map((n, i) => (
                  <li key={n}>
                    <Toggle
                      on={p.pickedStars.includes(n)}
                      onToggle={() => p.onToggleStars(n)}
                      disabled={p.starCounts[i] === 0 && !p.pickedStars.includes(n)}
                      label={`${n} of 5 stars, ${p.starCounts[i]} ${p.starCounts[i] === 1 ? 'game' : 'games'}`}
                    >
                      <Stars n={n} />
                      <span className="tabular text-muted">({p.starCounts[i]})</span>
                    </Toggle>
                  </li>
                ))}
              </ul>
            )}
          </fieldset>

          <fieldset>
            <legend className={legend}>Year</legend>
            {p.years.length === 0 ? (
              <p className="text-[13px] text-faint">The games have no release years yet.</p>
            ) : (
              <ul className="flex flex-wrap gap-2">
                <li>
                  <button
                    type="button"
                    aria-pressed={p.from === null && p.to === null}
                    onClick={() => p.onYears(null, null)}
                    className={chipClass(p.from === null && p.to === null)}
                  >
                    Any
                  </button>
                </li>
                {p.years.map((year) => {
                  const on =
                    (p.from !== null || p.to !== null) &&
                    (p.from === null || year >= p.from) &&
                    (p.to === null || year <= p.to)
                  const pick = () => {
                    const next = nextYearBounds(p.from, p.to, year)
                    p.onYears(next.from, next.to)
                  }
                  return (
                    <li key={year}>
                      <button type="button" aria-pressed={on} onClick={pick} className={`${chipClass(on)} tabular`}>
                        {year}
                      </button>
                    </li>
                  )
                })}
              </ul>
            )}
          </fieldset>
        </div>

        <div
          ref={footer}
          className="flex shrink-0 items-center gap-3 border-t @sm:justify-end border-line px-5 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]"
        >
          <Button variant="outline" className="h-9!" disabled={!active} onClick={p.onClear}>
            Clear
          </Button>
          <Button className="h-9! flex-1 text-[13px]! @sm:max-w-[240px]" onClick={close}>
            Show {p.shown} {p.shown === 1 ? 'game' : 'games'}
          </Button>
        </div>
      </section>
    </>
  )
}

function Stars({ n }: { n: number }) {
  return (
    <span aria-hidden className="flex gap-0.5">
      {[1, 2, 3, 4, 5].map((s) => (
        <Star key={s} className={`size-3.5 ${s <= n ? 'fill-ember text-ember' : 'fill-faint/35 text-faint/35'}`} />
      ))}
    </span>
  )
}

// A picked chip takes the ember edge. Shared by the category chips and the year chips.
function chipClass(on: boolean) {
  return `inline-flex h-9 items-center gap-1.5 rounded-[8px] border px-3 text-left text-[13px] font-semibold transition-[border-color,background-color,color,transform] duration-200 ease-out-expo active:scale-[0.98] disabled:pointer-events-none disabled:opacity-40 ${
    on ? 'border-ember bg-ember/10 text-ink' : 'border-line text-ink/85 hover:border-[#4a4a4a] hover:bg-raised'
  }`
}

// Toggle: a chip for one filter. The whole chip is the target.
function Toggle({
  on,
  onToggle,
  disabled,
  label,
  children,
}: {
  on: boolean
  onToggle: () => void
  disabled?: boolean
  label?: string
  children: ReactNode
}) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={on}
      aria-label={label}
      disabled={disabled}
      onClick={onToggle}
      className={chipClass(on)}
    >
      {children}
    </button>
  )
}

// CheckRow: a row with a square box ahead of its label, the whole row is the target; a radio row
// has a round one.
function CheckRow({
  on,
  onToggle,
  disabled,
  radio,
  children,
}: {
  on: boolean
  onToggle: () => void
  disabled?: boolean
  radio?: boolean
  children: ReactNode
}) {
  return (
    <button
      type="button"
      role={radio ? 'radio' : 'checkbox'}
      aria-checked={on}
      disabled={disabled}
      onClick={onToggle}
      className="relative flex min-h-9 sheet:min-h-11 w-full items-center gap-2.5 rounded-[8px] text-left font-sans text-[14px] text-ink/90 transition-colors hover:text-ink disabled:opacity-40"
    >
      <span
        aria-hidden
        className={`grid size-4 shrink-0 place-items-center ${radio ? 'rounded-full' : 'rounded-[4px]'} border transition-colors ${on ? 'border-ember bg-ember text-ground' : 'border-line bg-raised'}`}
      >
        {on &&
          (radio ? <span className="size-1.5 rounded-full bg-ground" /> : <Check className="size-3" strokeWidth={3} />)}
      </span>
      <span className="flex min-w-0 items-center gap-1">{children}</span>
    </button>
  )
}
