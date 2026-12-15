import { useQuery } from '@tanstack/react-query'
import { PadHint } from '../nav/PadHint'
import { ArrowDownUp, Search, SlidersHorizontal, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { gamesApi } from '../api/games'
import { FilterPanel } from '../components/FilterPanel'
import { GameCard } from '../components/GameCard'
import { Select } from '../components/Select'
import { StateScreen } from '../components/StateScreen'
import { SteamBar } from '../components/SteamBar'
import { Button, Chip, Segmented } from '../components/ui'
import { onTvApp } from '../tvApp'
import { SORTS, STAR_COUNTS, filterGames, genresOf, starsOf, yearsOf, type SortKey } from '../lib/library'
import { playState } from '../lib/steam'
import { REFRESH_MS, useCurrentPlay } from '../play/currentPlay'
import { PixelField } from '../components/PixelField'
import { FlipList } from '../lib/flip'
import { trackScrollTop } from '../lib/scrollFade'
import { AHEAD_MS } from '../nav/prefetch'
import { storedShow, storedSort, storedSwitch, storeShow, storeSort, storeSwitch, type Show } from '../lib/libraryPrefs'

// The filter panel's slide from the left (FilterPanel, drawer-in).
const PANEL_IN_MS = 340

// The search, the filters, the order and My/All change this page, not the site: they draw at once,
// outside a transition. In a transition React would snapshot the whole page for a view transition
// on every change (each key typed in the search), and Safari shows the snapshot instead of the
// live page meanwhile, so the switch's marker jumps instead of travelling.
const SAME_PAGE = { replace: true, flushSync: true }

// An ultrawide screen is low for its width: eight columns keep two rows of covers in sight. A tablet
// held upright keeps three, so a cover is not narrower than on a phone.
const GRID =
  'grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-5 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 ultra:grid-cols-8 tablet-portrait:grid-cols-3'

export function LibraryPage() {
  const [params, setParams] = useSearchParams()
  const query = params.get('q') ?? ''
  // The address gives new arrays each render; their contents are what the memos below follow.
  const genreKey = params.getAll('genre').join('\n')
  const starsKey = params.getAll('stars').join()
  const picked = useMemo(() => (genreKey ? genreKey.split('\n') : []), [genreKey])
  const pickedStars = useMemo(
    () =>
      starsKey
        .split(',')
        .map(Number)
        .filter((n) => STAR_COUNTS.includes(n)),
    [starsKey],
  )
  const year = (key: string) => {
    const v = Number(params.get(key))
    return Number.isInteger(v) && v > 0 ? v : null
  }
  const from = year('from')
  const to = year('to')
  const [panel, setPanel] = useState(false)
  const closePanel = useCallback(() => setPanel(false), [setPanel])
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
  const pickShow = (v: Show) => {
    storeShow(v)
    set('show', v)
  }
  const pickSort = (v: string) => {
    storeSort(v as SortKey)
    set('sort', v === 'name' ? null : v)
  }
  // The catalog follows the hub while the page is open: asked again every REFRESH_MS in sight
  // and when the player comes back to the tab.
  const games = useQuery({
    queryKey: ['catalog'],
    queryFn: gamesApi.list,
    staleTime: AHEAD_MS,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })
  const play = useCurrentPlay()
  const mode = games.data?.mode ?? 'MODE_CIRCLE'
  const steam = games.data?.steam

  const set = (key: string, value: string | null) =>
    setParams((p) => {
      if (value) p.set(key, value)
      else p.delete(key)
      return p
    }, SAME_PAGE)

  const all = useMemo(() => games.data?.games ?? [], [games.data])
  const states = useMemo(() => new Map(all.map((g) => [g.id, playState(g, mode, steam)])), [all, mode, steam])
  // In the steam mode the player sees their own games first, once Steam told which they are.
  const owned = all.filter((g) => states.get(g.id) === 'owned').length
  // An empty library has nothing to split into the player's games and the rest.
  const canFilter = mode === 'MODE_STEAM' && steam?.linked && steam.visible && !steam.unavailable && all.length > 0
  // The next visit's skeleton draws the switch's row only if this one had it.
  const loaded = !games.isPending && !games.isError
  useEffect(() => {
    if (loaded) storeSwitch(!!canFilter)
  }, [loaded, canFilter])
  const mine = canFilter && (params.get('show') ?? storedShow() ?? (owned > 0 ? 'mine' : 'all')) === 'mine'
  const pool = useMemo(() => (mine ? all.filter((g) => states.get(g.id) === 'owned') : all), [all, mine, states])
  const genres = useMemo(() => genresOf(pool), [pool])
  const years = useMemo(() => yearsOf(pool), [pool])
  const starCounts = useMemo(() => STAR_COUNTS.map((n) => pool.filter((g) => starsOf(g) === n).length), [pool])
  const shown = useMemo(
    () => filterGames(pool, { query, genres: picked, from, to, stars: pickedStars }, sort),
    [pool, query, picked, pickedStars, from, to, sort],
  )
  const filterCount = picked.length + pickedStars.length + (from !== null || to !== null ? 1 : 0)

  const toggle = (key: string, v: string) =>
    setParams((p) => {
      const next = p.getAll(key)
      p.delete(key)
      for (const x of next.includes(v) ? next.filter((x) => x !== v) : [...next, v]) p.append(key, x)
      return p
    }, SAME_PAGE)
  const toggleGenre = (g: string) => toggle('genre', g)
  const toggleStars = (n: number) => toggle('stars', String(n))
  const setYears = (f: number | null, t: number | null) =>
    setParams((p) => {
      if (f === null) p.delete('from')
      else p.set('from', String(f))
      if (t === null) p.delete('to')
      else p.set('to', String(t))
      return p
    }, SAME_PAGE)
  const clearFilters = () =>
    setParams((p) => {
      p.delete('genre')
      p.delete('stars')
      p.delete('from')
      p.delete('to')
      return p
    }, SAME_PAGE)
  // X clears the filters, as it does in the filters' window, while no window is open.
  useEffect(() => {
    if (filterCount === 0) return
    const onButton = (e: Event) => {
      if ((e as CustomEvent<string>).detail === 'x' && !document.querySelector('[aria-modal="true"]')) clearFilters()
    }
    window.addEventListener('pad:button', onButton)
    return () => window.removeEventListener('pad:button', onButton)
  })
  const yearLabel =
    from !== null && to !== null
      ? from === to
        ? `${from}`
        : `${from}–${to}`
      : from !== null
        ? `From ${from}`
        : `Until ${to}`

  return (
    <div className="flex h-full flex-col pt-6 sm:pt-8 short:pt-3">
      <PixelField at="50% 30%" fixed={false} />
      {/* On an ultrawide screen the switch, the search with its buttons and the Steam line
          share one row; the filter chips go under it. */}
      <div className="flex shrink-0 flex-col ultra:grid ultra:grid-cols-[auto_minmax(0,1fr)_auto] ultra:items-center ultra:gap-x-20">
        <div className="shrink-0 ultra:col-start-2 ultra:row-start-1">
          {/* The nav already says where the player is; the title is for screen readers only, and
            the count moves into the search field. */}
          <h1 className="sr-only">Library</h1>
          {/* A screen reader hears what a search or a filter left, as the eye sees the grid change. */}
          {!games.isPending && (
            <p className="sr-only" aria-live="polite">
              {shown.length} {shown.length === 1 ? 'game' : 'games'}
            </p>
          )}
          {/* One row as wide as the filter panel under it; on a phone the search takes a row of
            its own and the two buttons share the next. */}
          <div className="relative z-20 grid grid-cols-2 gap-2 sm:flex sm:items-center sm:gap-3">
            <label className="group tap-44 relative col-span-2 min-w-0 sm:flex-1">
              <span className="sr-only">Search games</span>
              <Search
                className="pointer-events-none absolute top-1/2 left-4 size-[18px] -translate-y-1/2 text-faint transition-colors duration-(--dur-2) group-focus-within:text-ember"
                aria-hidden
              />
              <input
                type="search"
                value={query}
                onChange={(e) => set('q', e.target.value || null)}
                placeholder={
                  all.length > 0 ? `Search ${all.length} ${all.length === 1 ? 'game' : 'games'}` : 'Search games'
                }
                className="h-9 w-full rounded-[8px] border border-line bg-surface pr-4 pl-11 text-[14px] transition-[border-color,background-color,box-shadow] duration-(--dur-2) ease-out-expo placeholder:text-faint hover:border-[#4a4a4a] hover:bg-raised focus:bg-surface focus:outline-none"
              />
            </label>
            {!tv && (
              <button
                type="button"
                aria-expanded={panel}
                aria-controls="library-filters"
                onClick={() => setPanel((v) => !v)}
                className="tap-44 flex h-9 shrink-0 items-center justify-center gap-2 rounded-[8px] border border-line bg-surface px-4 text-[13px] font-semibold transition-[border-color,background-color,box-shadow,transform] duration-(--dur-2) ease-out-expo hover:border-[#4a4a4a] hover:bg-raised active:bg-raised press aria-expanded:border-ember aria-expanded:shadow-[0_0_0_4px_rgba(245,165,36,0.12)]"
              >
                <SlidersHorizontal className="size-[16px] text-muted" aria-hidden />
                <span>Filters</span>
                {filterCount > 0 && (
                  <span className="tabular grid h-5 min-w-5 place-items-center rounded-full bg-ember px-1.5 text-[12px] font-bold text-ground">
                    {filterCount}
                  </span>
                )}
              </button>
            )}
            {!tv && (
              // The filters' window lines up with this button's right edge (FilterPanel).
              <div data-filter-anchor className="min-w-0">
                <Select
                  compact
                  label="Sort by"
                  value={sort}
                  options={SORTS.map((o) => ({ value: o.key, label: o.label }))}
                  onChange={pickSort}
                  icon={<ArrowDownUp className="size-[16px] text-muted" aria-hidden />}
                  onOpen={closePanel}
                />
              </div>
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
          <div
            className="mt-5 flex shrink-0 flex-wrap items-center gap-2 ultra:col-span-3 ultra:row-start-2"
            aria-label="Active filters"
          >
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
              className="tap-44 flex h-9 items-center gap-2 px-2 text-[13px] font-semibold text-muted transition-colors hover:text-ink"
            >
              Clear all
              <PadHint label="X" />
            </button>
          </div>
        )}

        {/* The tabs and the Steam line share one row; a notice too long for it wraps below. */}
        <div className="mt-6 flex shrink-0 flex-wrap items-center gap-x-16 gap-y-4 empty:hidden max-sm:mt-3 short:mt-3 short:gap-y-2 ultra:contents">
          {/* While the catalog loads, the switch and the Steam line keep their places when the
              last visit had them. */}
          {games.isPending && storedSwitch() && (
            <>
              <div
                aria-hidden
                data-switch-placeholder
                className="skeleton h-11 w-64 shrink-0 rounded-[10px] max-sm:w-full ultra:col-start-1 ultra:row-start-1"
              />
              <div
                aria-hidden
                className="ml-auto flex h-9 items-center max-sm:ml-0 max-sm:w-full ultra:col-start-3 ultra:row-start-1"
              >
                <span className="skeleton h-3.5 w-48 rounded-full" />
              </div>
            </>
          )}
          {canFilter && (
            <div className="relative shrink-0 max-sm:w-full ultra:col-start-1 ultra:row-start-1">
              <Segmented
                label="Show"
                className="max-sm:w-full"
                items={[
                  { value: 'mine', label: `My games (${owned})` },
                  { value: 'all', label: `All games (${all.length})` },
                ]}
                value={mine ? 'mine' : 'all'}
                onPick={pickShow}
              />
              <span className="absolute top-1/2 left-full ml-2 flex -translate-y-1/2 gap-1 compact:hidden">
                <PadHint label="LT" />
                <PadHint label="RT" />
              </span>
            </div>
          )}

          {mode === 'MODE_STEAM' && !games.isPending && (
            // Not linked: the link notice takes the whole row, so the call to link stands out.
            // Linked and read: a quiet line pushed to the row's right end, clear of the LT/RT hints. A
            // notice (not linked, a hidden profile, Steam silent) takes the whole row.
            <div
              className={
                steam?.linked && steam.visible && !steam.unavailable
                  ? 'ml-auto min-w-0 max-w-full max-sm:ml-0 max-sm:w-full ultra:col-start-3 ultra:row-start-1'
                  : 'w-full ultra:col-span-3 ultra:row-start-3 ultra:mt-6'
              }
            >
              <SteamBar steam={steam} />
            </div>
          )}
        </div>
      </div>

      {/* The only scroll of the page: the grid under the fixed header. The inset keeps the
          hover lift and the focus corners of the edge cards inside the scroll box. The foot
          fades where the screen cuts the grid; the head fades the same way once the grid
          has moved, so a cover never ends on a hard edge under the toolbar. */}
      <div
        onScroll={trackScrollTop}
        // The gamepad's focus lands here on arrival: the first cover, or an empty state's button.
        data-pad-landing
        data-pad-scroll
        className="scroll-fade-head -mx-5 mt-6 min-h-0 flex-1 overflow-y-auto px-5 pt-5 short:mt-2 short:pt-3"
      >
        {games.isPending ? (
          <div role="status">
            <span className="sr-only">Loading the library</span>
            <ul aria-hidden className={GRID}>
              {/* Enough for full rows at every column count (2, 3, 4, 6, 8; 5 fills four rows): the
                  screen cuts them, and no row of one card stands alone in sight. */}
              {Array.from({ length: 24 }, (_, i) => (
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
            text={
              navigator.onLine
                ? 'The library did not load. The hub may be down — try again.'
                : 'You are offline. The library loads again by itself once the connection is back.'
            }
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
              <Button variant="ghost" onClick={() => pickShow('all')}>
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
              <Button variant="ghost" onClick={() => setParams({}, SAME_PAGE)}>
                <X className="size-4" aria-hidden /> Clear filters
              </Button>
            }
          />
        ) : (
          <FlipList flipKey={shown.map((g) => g.id).join()} className={`${GRID} dim-unfocused`}>
            {shown.map((g) => (
              <li key={g.id} data-flip={g.id}>
                <GameCard game={g} state={states.get(g.id)} play={play?.gameId === g.id ? play : undefined} />
              </li>
            ))}
          </FlipList>
        )}
      </div>
    </div>
  )
}
