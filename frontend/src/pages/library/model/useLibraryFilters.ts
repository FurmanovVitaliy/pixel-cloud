import { useEffect, useMemo } from 'react'
import { useSearchParams } from 'react-router'
import { STAR_COUNTS, storedSort, storeSort, type SortKey } from '@/entities/game'
import { modalOpen } from '@/shared/lib/overlay'

// The search, the filters, the order and My/All change this page, not the site: they draw at once,
// outside a transition. In a transition React would snapshot the whole page for a view transition
// on every change (each key typed in the search), and Safari shows the snapshot instead of the
// live page meanwhile, so the switch's marker jumps instead of travelling.
const SAME_PAGE = { replace: true, flushSync: true }

// useLibraryFilters reads the library's search, filters and order from the address and changes
// them there, so a reload or a shared link shows the same choice.
export function useLibraryFilters() {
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
  const sort = (params.get('sort') as SortKey) || storedSort() || 'name'

  const set = (key: string, value: string | null) =>
    setParams((p) => {
      if (value) p.set(key, value)
      else p.delete(key)
      return p
    }, SAME_PAGE)
  const pickSort = (v: string) => {
    storeSort(v as SortKey)
    set('sort', v === 'name' ? null : v)
  }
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
  const clear = (search: boolean) =>
    setParams((p) => {
      if (search) p.delete('q')
      p.delete('genre')
      p.delete('stars')
      p.delete('from')
      p.delete('to')
      return p
    }, SAME_PAGE)
  const clearFilters = () => clear(false)
  const clearAll = () => clear(true)
  const filterCount = picked.length + pickedStars.length + (from !== null || to !== null ? 1 : 0)

  // X clears the filters, as it does in the filters' window, while no window is open.
  useEffect(() => {
    if (filterCount === 0) return
    const onButton = (e: Event) => {
      if ((e as CustomEvent<string>).detail === 'x' && !modalOpen()) clearFilters()
    }
    window.addEventListener('pad:button', onButton)
    return () => window.removeEventListener('pad:button', onButton)
  })

  return {
    params,
    query,
    picked,
    pickedStars,
    from,
    to,
    sort,
    filterCount,
    set,
    pickSort,
    toggleGenre,
    toggleStars,
    setYears,
    clearFilters,
    clearAll,
  }
}
