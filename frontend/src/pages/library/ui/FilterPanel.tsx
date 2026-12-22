import { Star, X } from 'lucide-react'
import { useEffect, useLayoutEffect, useState, type ReactNode } from 'react'
import { nextYearBounds, STAR_COUNTS } from '@/entities/game'
import { usePresence } from '@/shared/lib/usePresence'
import { onTvApp } from '@/shared/lib/tvApp'
import { BottomSheet, Button, CheckRow, SHEET_OUT_MS, Toggle, chipClass } from '@/shared/ui'
import { PadHint } from '@/shared/pad/PadHint'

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

// How long the window under the toolbar and the TV's panel take to go.
const POP_OUT_MS = 140
const DRAWER_OUT_MS = 260

// FilterPanel: categories, rating, release years, opened by the Filters button. A bottom sheet on a
// phone and a tablet, put away by a drag; a window under the toolbar on a desktop; on the TV one
// column of check rows slid in from the left, sort first. Every closing plays its way out: the
// parent closes it at once (onClose) and the panel stays for its exit (usePresence).
export function FilterPanel(p: FilterPanelProps) {
  const [narrow] = useState(() => window.matchMedia(NARROW).matches)
  const tv = onTvApp()
  const kind = tv ? 'drawer' : narrow ? 'sheet' : 'pop'
  const { mounted, leaving } = usePresence(
    p.open,
    kind === 'sheet' ? SHEET_OUT_MS : kind === 'drawer' ? DRAWER_OUT_MS : POP_OUT_MS,
  )
  if (!mounted) return null
  return <Panel {...p} kind={kind} leaving={leaving} />
}

function Panel(p: FilterPanelProps & { kind: 'sheet' | 'pop' | 'drawer'; leaving: boolean }) {
  const { kind, leaving, onClose, onClear } = p

  // The gamepad answers the footer with its own buttons: X clears, Y shows the games.
  useEffect(() => {
    if (leaving) return
    const onButton = (e: Event) => {
      const b = (e as CustomEvent<string>).detail
      if (b === 'x') onClear()
      else if (b === 'y') onClose()
    }
    window.addEventListener('pad:button', onButton)
    return () => window.removeEventListener('pad:button', onButton)
  }, [leaving, onClose, onClear])

  // The focus opens on the first category, once the sheet has risen: a ring following a moving row
  // shakes. The TV's panel opens on the order (LibraryPage).
  useEffect(() => {
    if (kind === 'drawer') return
    const timer = window.setTimeout(
      () =>
        document
          .querySelector<HTMLElement>('#library-filters [data-categories] button:not(:disabled)')
          ?.focus({ preventScroll: true }),
      kind === 'sheet' ? 400 : 0,
    )
    return () => window.clearTimeout(timer)
  }, [kind])

  const title = p.sort ? 'Sort & filter' : 'Filters'
  const head = (
    <div className={`flex items-center justify-between px-5 ${kind === 'sheet' ? 'pb-1' : 'pt-5 pb-1'}`}>
      <h2 className="font-sans text-[13px] font-semibold tracking-[0.06em] text-muted uppercase">{title}</h2>
      <button
        type="button"
        data-pad-close
        aria-label="Close filters"
        // A press on the close button is not the start of a drag of the sheet.
        onPointerDown={(e) => e.stopPropagation()}
        onClick={onClose}
        className="press relative grid size-11 place-items-center rounded-[8px] text-muted transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/8 hover:text-ink active:bg-white/8"
      >
        <X className="size-4" aria-hidden />
      </button>
    </div>
  )
  const body = (
    <div className="scroll-fade flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto overscroll-contain px-5 pt-2">
      <Groups {...p} tv={kind === 'drawer'} />
    </div>
  )
  const active = p.picked.length > 0 || p.pickedStars.length > 0 || p.from !== null || p.to !== null
  const footer = (
    <div className="flex shrink-0 items-center gap-3 border-t border-line px-5 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] @sm:justify-end">
      <Button variant="outline" className="tap-44 h-9!" disabled={!active} onClick={onClear}>
        Clear
        <PadHint label="X" />
      </Button>
      <Button className="tap-44 h-9! flex-1 text-[13px]! @sm:max-w-[240px]" onClick={onClose}>
        Show {p.shown} {p.shown === 1 ? 'game' : 'games'}
        <PadHint label="Y" className="border-ground/30! text-ground/70!" />
      </Button>
    </div>
  )

  if (kind === 'sheet')
    return (
      <BottomSheet
        leaving={leaving}
        onClose={onClose}
        label={title}
        head={head}
        footer={footer}
        id="library-filters"
        className="@container"
      >
        {body}
      </BottomSheet>
    )
  return (
    <Floating kind={kind} leaving={leaving} onClose={onClose} label={title}>
      {head}
      {body}
      {footer}
    </Floating>
  )
}

// The window under the toolbar (a desktop) or the TV's panel from the left edge, over a scrim.
function Floating({
  kind,
  leaving,
  onClose,
  label,
  children,
}: {
  kind: 'pop' | 'drawer'
  leaving: boolean
  onClose: () => void
  label: string
  children: ReactNode
}) {
  // The window hangs under the toolbar with its right edge on the sort button's
  // (data-filter-anchor), wherever the toolbar puts that button.
  const [anchor, setAnchor] = useState<{ top: number; right: number } | null>(null)
  useLayoutEffect(() => {
    if (kind !== 'pop') return
    const place = () => {
      const r = document.querySelector('[data-filter-anchor]')?.getBoundingClientRect()
      setAnchor(r ? { top: Math.round(r.bottom + 12), right: Math.round(window.innerWidth - r.right) } : null)
    }
    place()
    window.addEventListener('resize', place)
    return () => window.removeEventListener('resize', place)
  }, [kind])

  useEffect(() => {
    if (leaving) return
    const escape = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    document.addEventListener('keydown', escape)
    return () => document.removeEventListener('keydown', escape)
  }, [leaving, onClose])

  return (
    <>
      <div
        aria-hidden
        onClick={onClose}
        className={`fixed inset-0 z-40 bg-black/60 ${leaving ? 'animate-[fade-out_var(--dur-3)_var(--ease-in-quick)_forwards]' : 'animate-[fade-in_var(--dur-2)_ease-out]'}`}
      />
      <section
        id="library-filters"
        role="dialog"
        aria-modal="true"
        aria-label={label}
        inert={leaving}
        style={kind === 'pop' && anchor ? { top: anchor.top, right: anchor.right, left: 'auto' } : undefined}
        className={`@container fixed z-50 flex flex-col bg-surface shadow-[0_0_60px_-20px_rgba(0,0,0,0.8)] ${
          kind === 'drawer'
            ? `inset-y-0 left-0 w-[320px] border-r border-line ${leaving ? 'animate-[drawer-out_260ms_var(--ease-in-quick)_forwards]' : 'animate-[drawer-in_320ms_var(--ease-out-expo)]'}`
            : `filter-pop top-[156px] max-h-[calc(100dvh-172px)] w-[min(32rem,calc(100vw-10rem))] origin-top-right rounded-[16px] border border-line ${leaving ? 'animate-[menu-out_140ms_var(--ease-in-quick)_forwards]' : 'animate-[menu-in_var(--dur-3)_var(--ease-out-expo)]'}`
        }`}
      >
        {children}
      </section>
    </>
  )
}

// The groups of filters: chips everywhere, check rows on the TV.
function Groups(p: FilterPanelProps & { tv: boolean }) {
  const [allGenres, setAllGenres] = useState(false)
  const genres = allGenres ? p.genres : p.genres.slice(0, FIRST_GENRES)
  // A picked genre stays in sight even when the list is cut.
  const hiddenPicked = allGenres ? [] : p.picked.filter((g) => !genres.includes(g))
  // The panel speaks at the page's size: small headings, 36 px rows and controls.
  const legend = 'mb-2 text-[15px] font-semibold text-ink'
  const more = p.genres.length > FIRST_GENRES && (
    <button
      type="button"
      onClick={() => setAllGenres((v) => !v)}
      className="relative mt-1 h-9 text-[13px] font-semibold text-ink underline decoration-ink/40 underline-offset-4 transition-[text-decoration-color] duration-(--dur-2) hover:decoration-ink"
    >
      {allGenres ? 'Show fewer' : `Show all ${p.genres.length}`}
    </button>
  )

  return (
    <>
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

      <fieldset data-categories>
        <legend className={legend}>Categories</legend>
        {p.genres.length === 0 ? (
          <p className="text-[13px] text-faint">The games have no genres yet.</p>
        ) : p.tv ? (
          // Two columns where the panel has room, three on a wide one; one in the TV drawer.
          <ul className="grid grid-cols-1 gap-x-6 @sm:grid-cols-2 @xl:grid-cols-3">
            {[...genres, ...hiddenPicked].map((g) => (
              <li key={g}>
                <CheckRow on={p.picked.includes(g)} onToggle={() => p.onToggleGenre(g)}>
                  {g}
                </CheckRow>
              </li>
            ))}
            {more && <li className="col-span-full">{more}</li>}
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
            {more && <li className="basis-full">{more}</li>}
          </ul>
        )}
      </fieldset>

      <fieldset>
        <legend className={legend}>Rating</legend>
        {p.tv ? (
          <ul className="flex flex-col">
            {STAR_COUNTS.map((n, i) => (
              <li key={n}>
                <CheckRow
                  on={p.pickedStars.includes(n)}
                  onToggle={() => p.onToggleStars(n)}
                  disabled={p.starCounts[i] === 0 && !p.pickedStars.includes(n)}
                >
                  <span className="sr-only">{n} of 5 stars</span>
                  <Stars n={n} gap="gap-1" />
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
    </>
  )
}

function Stars({ n, gap = 'gap-0.5' }: { n: number; gap?: string }) {
  return (
    <span aria-hidden className={`flex ${gap}`}>
      {[1, 2, 3, 4, 5].map((s) => (
        <Star key={s} className={`size-3.5 ${s <= n ? 'fill-ember text-ember' : 'fill-faint/35 text-faint/35'}`} />
      ))}
    </span>
  )
}
