import { useQuery } from '@tanstack/react-query'
import { PadHint } from '../nav/PadHint'
import { ArrowDownUp, Search, SlidersHorizontal, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type UIEvent } from 'react'
import { useSearchParams } from 'react-router'
import { gamesApi } from '../api/games'
import { FilterPanel } from '../components/FilterPanel'
import { GameCard } from '../components/GameCard'
import { Select } from '../components/Select'
import { StateScreen } from '../components/StateScreen'
import { SteamBar } from '../components/SteamBar'
import { Button } from '../components/ui'
import { onTvApp } from '../tvApp'
import { SORTS, STAR_COUNTS, filterGames, genresOf, starsOf, yearsOf, type SortKey } from '../lib/library'
import { playState } from '../lib/steam'
import { REFRESH_MS, useCurrentPlay } from '../play/currentPlay'
import { PixelField } from '../components/PixelField'

// The player's last sort stays in this browser: the library opens sorted the same way next time.
const SORT_KEY = 'pixelcloud.library.sort'

function storedSort(): SortKey | null {
  try {
    const v = localStorage.getItem(SORT_KEY)
    return SORTS.some((s) => s.key === v) ? (v as SortKey) : null
  } catch {
    return null
  }
}

function storeSort(sort: SortKey) {
  try {
    localStorage.setItem(SORT_KEY, sort)
  } catch {
    // A browser without storage sorts by name next time.
  }
}

// The filter panel's slide from the left (FilterPanel, drawer-in).
const PANEL_IN_MS = 340

// The grid's head fade reads this. The mask itself lives in scroll-fade-head.
function trackGridScroll(e: UIEvent<HTMLDivElement>) {
  e.currentTarget.style.setProperty('--scroll-top', `${e.currentTarget.scrollTop}px`)
}

const GRID = 'grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-5 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6'

export function LibraryPage() {
  const [params, setParams] = useSearchParams()
  const query = params.get('q') ?? ''
  const picked = params.getAll('genre')
  const pickedStars = params
    .getAll('stars')
    .map(Number)
    .filter((n) => STAR_COUNTS.includes(n))
  const year = (key: string) => {
    const v = Number(params.get(key))
    return Number.isInteger(v) && v > 0 ? v : null
  }
  const from = year('from')
  const to = year('to')
  const [panel, setPanel] = useState(false)
  const closePanel = useCallback(() => setPanel(false), [])
  const sort = (params.get('sort') as SortKey) || storedSort() || 'name'
  // The TV app keeps the toolbar to the search: the filters and the order are one panel that the
  // gamepad pulls out past the left edge and pushes back past its right one.
  const tv = onTvApp()
  // Where the focus was before the panel, to go back to once it closes.
  const before = useRef<HTMLElement | null>(null)
  const openPanel = (from: Element | null) => {
    before.current = from instanceof HTMLElement ? from : null
    setPanel(true)
  }
  useEffect(() => {
    if (!tv) return
    const onEdge = (e: Event) => {
      const dir = (e as CustomEvent<string>).detail
      if (dir !== (panel ? 'right' : 'left')) return
      e.preventDefault()
      // The panel's own close slides it out first.
      if (panel) document.querySelector<HTMLElement>('#library-filters [data-pad-close]')?.click()
      else {
        before.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
        setPanel(true)
      }
    }
    window.addEventListener('pad:edge', onEdge)
    return () => window.removeEventListener('pad:edge', onEdge)
  }, [tv, panel])
  // The focus enters the panel once it has slid in: a ring following a moving row shakes. It
  // opens on the order picked; closed, the focus goes back where it was.
  useEffect(() => {
    if (!tv) return
    if (panel) {
      const timer = window.setTimeout(
        () =>
          document
            .querySelector<HTMLElement>('#library-filters [role="radio"][aria-checked="true"]')
            ?.focus({ preventScroll: true }),
        PANEL_IN_MS,
      )
      return () => window.clearTimeout(timer)
    }
    if (before.current?.isConnected) before.current.focus({ preventScroll: true })
    before.current = null
  }, [tv, panel])
  const pickSort = (v: string) => {
    storeSort(v as SortKey)
    set('sort', v === 'name' ? null : v)
  }
  // The catalog follows the hub while the page is open: asked again every REFRESH_MS in sight
  // and when the player comes back to the tab.
  const games = useQuery({
    queryKey: ['catalog'],
    queryFn: gamesApi.list,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })
  const play = useCurrentPlay()
  const mode = games.data?.mode ?? 'MODE_CIRCLE'
  const steam = games.data?.steam

  const set = (key: string, value: string | null) =>
    setParams(
      (p) => {
        if (value) p.set(key, value)
        else p.delete(key)
        return p
      },
      { replace: true },
    )

  const all = useMemo(() => games.data?.games ?? [], [games.data])
  const states = useMemo(() => new Map(all.map((g) => [g.id, playState(g, mode, steam)])), [all, mode, steam])
  // In the steam mode the player sees their own games first, once Steam told which they are.
  const owned = all.filter((g) => states.get(g.id) === 'owned').length
  const canFilter = mode === 'MODE_STEAM' && steam?.linked && steam.visible && !steam.unavailable
  const mine = canFilter && (params.get('show') ?? (owned > 0 ? 'mine' : 'all')) === 'mine'
  const pool = useMemo(() => (mine ? all.filter((g) => states.get(g.id) === 'owned') : all), [all, mine, states])
  const genres = useMemo(() => genresOf(pool), [pool])
  const years = useMemo(() => yearsOf(pool), [pool])
  const starCounts = useMemo(() => STAR_COUNTS.map((n) => pool.filter((g) => starsOf(g) === n).length), [pool])
  const shown = useMemo(
    () => filterGames(pool, { query, genres: picked, from, to, stars: pickedStars }, sort),
    // picked and pickedStars are new arrays each render; their contents are what matter.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [pool, query, picked.join('\n'), pickedStars.join(), from, to, sort],
  )
  const filterCount = picked.length + pickedStars.length + (from !== null || to !== null ? 1 : 0)

  const toggle = (key: string, v: string) =>
    setParams(
      (p) => {
        const next = p.getAll(key)
        p.delete(key)
        for (const x of next.includes(v) ? next.filter((x) => x !== v) : [...next, v]) p.append(key, x)
        return p
      },
      { replace: true },
    )
  const toggleGenre = (g: string) => toggle('genre', g)
  const toggleStars = (n: number) => toggle('stars', String(n))
  const setYears = (f: number | null, t: number | null) =>
    setParams(
      (p) => {
        if (f === null) p.delete('from')
        else p.set('from', String(f))
        if (t === null) p.delete('to')
        else p.set('to', String(t))
        return p
      },
      { replace: true },
    )
  const clearFilters = () =>
    setParams(
      (p) => {
        p.delete('genre')
        p.delete('stars')
        p.delete('from')
        p.delete('to')
        return p
      },
      { replace: true },
    )
  const yearLabel =
    from !== null && to !== null
      ? from === to
        ? `${from}`
        : `${from}–${to}`
      : from !== null
        ? `From ${from}`
        : `Until ${to}`

  return (
    <div className="flex h-full flex-col pt-6 sm:pt-8">
      <PixelField at="50% 30%" />
      <div className="shrink-0">
        {/* The nav already says where the player is; the title is for screen readers only, and
            the count moves into the search field. */}
        <h1 className="sr-only">Library</h1>
        {/* One row as wide as the filter panel under it; on a phone the search takes a row of
            its own and the two buttons share the next. */}
        <div
          style={{ '--i': 1 } as CSSProperties}
          className="rise relative z-20 grid grid-cols-2 gap-2 sm:flex sm:items-center sm:gap-3"
        >
          <label className="group relative col-span-2 min-w-0 sm:flex-1">
            <span className="sr-only">Search games</span>
            <Search
              className="pointer-events-none absolute top-1/2 left-4 size-[18px] -translate-y-1/2 text-faint transition-colors duration-200 group-focus-within:text-ember"
              aria-hidden
            />
            <input
              type="search"
              value={query}
              onChange={(e) => set('q', e.target.value || null)}
              placeholder={
                all.length > 0 ? `Search ${all.length} ${all.length === 1 ? 'game' : 'games'}` : 'Search games'
              }
              className="h-9 w-full rounded-[8px] border border-line bg-surface pr-4 pl-11 text-[14px] transition-[border-color,background-color,box-shadow] duration-200 ease-out-expo placeholder:text-faint hover:border-[#4a4a4a] hover:bg-raised focus:bg-surface focus:outline-none"
            />
          </label>
          {!tv && (
            <button
              type="button"
              aria-expanded={panel}
              aria-controls="library-filters"
              onClick={() => setPanel((v) => !v)}
              className="flex h-9 shrink-0 items-center justify-center gap-2 rounded-[8px] border border-line bg-surface px-4 text-[13px] font-semibold transition-[border-color,background-color,box-shadow] duration-200 ease-out-expo hover:border-[#4a4a4a] hover:bg-raised active:scale-[0.98] aria-expanded:border-ember aria-expanded:shadow-[0_0_0_4px_rgba(245,165,36,0.12)]"
            >
              <SlidersHorizontal className="size-[16px] text-muted" aria-hidden />
              <span>Filters</span>
              {filterCount > 0 && (
                <span className="tabular grid h-5 min-w-5 place-items-center rounded-full bg-ember px-1.5 text-[11px] font-bold text-ground">
                  {filterCount}
                </span>
              )}
            </button>
          )}
          {!tv && (
            <Select
              compact
              label="Sort by"
              value={sort}
              options={SORTS.map((o) => ({ value: o.key, label: o.label }))}
              onChange={pickSort}
              icon={<ArrowDownUp className="size-[16px] text-muted" aria-hidden />}
              onOpen={closePanel}
            />
          )}
        </div>
      </div>

      <div className="shrink-0">
        <FilterPanel
          open={panel}
          onClose={closePanel}
          genres={genres}
          years={years}
          picked={picked}
          starCounts={starCounts}
          pickedStars={pickedStars}
          onToggleStars={toggleStars}
          from={from}
          to={to}
          onToggleGenre={toggleGenre}
          onYears={setYears}
          onClear={clearFilters}
          shown={shown.length}
          sort={
            tv
              ? { value: sort, options: SORTS.map((o) => ({ value: o.key, label: o.label })), onChange: pickSort }
              : undefined
          }
        />
        {/* The TV's hint that the panel waits past the left edge: a quiet handle there, the way
            a TV app's collapsed side menu shows its icons (Android TV navigation drawer). The
            focus on it opens the panel. */}
        {tv && !panel && (
          <button
            type="button"
            aria-label="Sort and filter"
            onFocus={(e) => openPanel(e.relatedTarget)}
            onClick={() => openPanel(document.activeElement)}
            className="fixed top-1/2 left-0 z-30 flex -translate-y-1/2 flex-col items-center gap-4 rounded-r-[12px] border border-l-0 border-line bg-surface/70 px-2.5 py-4 text-muted"
          >
            <span className="relative">
              <SlidersHorizontal className="size-[18px]" aria-hidden />
              {filterCount > 0 && (
                <span className="tabular absolute -top-2 -right-2.5 grid size-4 place-items-center rounded-full bg-ember text-[10px] font-bold text-ground">
                  {filterCount}
                </span>
              )}
            </span>
            <ArrowDownUp className="size-[18px]" aria-hidden />
          </button>
        )}
      </div>

      {filterCount > 0 && (
        <div className="mt-5 flex shrink-0 flex-wrap items-center gap-2" aria-label="Active filters">
          {picked.map((g) => (
            <Chip key={g} label={g} onRemove={() => toggleGenre(g)} />
          ))}
          {pickedStars.map((n) => (
            <Chip key={`stars-${n}`} label={`${n} ★`} onRemove={() => toggleStars(n)} />
          ))}
          {(from !== null || to !== null) && <Chip label={yearLabel} onRemove={() => setYears(null, null)} />}
          <button
            type="button"
            onClick={clearFilters}
            className="h-8 px-2 text-[13px] font-semibold text-muted transition-colors hover:text-ink"
          >
            Clear all
          </button>
        </div>
      )}

      {/* The tabs and the Steam line share one row; a notice too long for it wraps below.
          They rise with the search row and the covers. */}
      <div
        style={{ '--i': 2 } as CSSProperties}
        className="rise mt-6 flex shrink-0 flex-wrap items-center gap-x-16 gap-y-4 empty:hidden"
      >
        {canFilter && (
          <div className="relative shrink-0 compact:w-full">
            <div className="flex gap-1 rounded-[10px] bg-surface p-1" role="group" aria-label="Show" data-pad-tabs>
              {(['mine', 'all'] as const).map((v) => {
                const on = (v === 'mine') === mine
                return (
                  <button
                    key={v}
                    type="button"
                    aria-pressed={on}
                    data-pad-item
                    onClick={() => set('show', v)}
                    className={`h-9 rounded-[8px] px-4 text-[13px] compact:flex-1 font-semibold transition-[background-color,color,transform] duration-200 ease-out-expo active:scale-[0.98] ${
                      on ? 'bg-ink text-ground' : 'text-ink/80 hover:bg-raised hover:text-ink'
                    }`}
                  >
                    {v === 'mine' ? `My games (${owned})` : `All games (${all.length})`}
                  </button>
                )
              })}
            </div>
            <span className="absolute top-1/2 left-full ml-2 flex -translate-y-1/2 gap-1 compact:hidden">
              <PadHint label="LT" />
              <PadHint label="RT" />
            </span>
          </div>
        )}

        {mode === 'MODE_STEAM' && !games.isPending && (
          // Not linked: the link notice takes the whole row, so the call to link stands out.
          // Linked: a quiet line pushed to the row's right end, clear of the LT/RT hints.
          <div className={steam?.linked ? 'ml-auto min-w-0 max-w-full compact:ml-0 compact:w-full' : 'w-full'}>
            <SteamBar steam={steam} />
          </div>
        )}
      </div>

      {/* The only scroll of the page: the grid under the fixed header. The inset keeps the
          hover lift and the focus corners of the edge cards inside the scroll box. The foot
          fades where the screen cuts the grid; the head fades the same way once the grid
          has moved, so a cover never ends on a hard edge under the toolbar. */}
      <div onScroll={trackGridScroll} className="scroll-fade-head -mx-5 mt-6 min-h-0 flex-1 overflow-y-auto px-5 pt-5">
        {games.isPending ? (
          <div role="status">
            <span className="sr-only">Loading the library</span>
            <ul aria-hidden className={GRID}>
              {Array.from({ length: 6 }, (_, i) => (
                <li key={i}>
                  <div className="skeleton aspect-[3/4] rounded-[14px]" />
                </li>
              ))}
            </ul>
          </div>
        ) : games.isError ? (
          <StateScreen
            kind="error"
            title="Error!"
            text="The library did not load. The hub may be down — try again."
            action={<Button onClick={() => games.refetch()}>Try again</Button>}
          />
        ) : all.length === 0 ? (
          <StateScreen
            kind="empty"
            title="No games yet"
            text="The library fills in once a server is online and has scanned its games."
          />
        ) : mine && pool.length === 0 ? (
          <StateScreen
            kind="empty"
            title="None of your games yet"
            text="The servers have none of the games your Steam account owns."
            action={
              <Button variant="ghost" onClick={() => set('show', 'all')}>
                Show all games
              </Button>
            }
          />
        ) : shown.length === 0 ? (
          <StateScreen
            kind="empty"
            title="No results found"
            text="We can't find any game matching your search."
            action={
              <Button variant="ghost" onClick={() => setParams({}, { replace: true })}>
                <X className="size-4" aria-hidden /> Clear filters
              </Button>
            }
          />
        ) : (
          <ul className={`${GRID} dim-unfocused`}>
            {shown.map((g, i) => (
              <li key={g.id} className="rise" style={{ '--i': Math.min(i, 12) } as CSSProperties}>
                <GameCard game={g} state={states.get(g.id)} play={play?.gameId === g.id ? play : undefined} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}

function Chip({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <span className="rise inline-flex h-8 items-center gap-1 rounded-full border border-ember/50 bg-ember/10 pr-1 pl-3 text-[13px] font-semibold">
      {label}
      <button
        type="button"
        aria-label={`Remove ${label}`}
        onClick={onRemove}
        className="grid size-6 place-items-center rounded-full text-ink/70 transition-colors hover:bg-white/10 hover:text-ink"
      >
        <X className="size-3.5" aria-hidden />
      </button>
    </span>
  )
}
