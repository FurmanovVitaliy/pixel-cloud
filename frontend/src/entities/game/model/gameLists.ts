import { useCallback, useMemo, useSyncExternalStore } from 'react'

// The player's own lists of games, kept in this browser: the pinned ones and the last launched.
const PIN_PREFIX = 'pixelcloud.library.pins.'
const RECENT_PREFIX = 'pixelcloud.home.recent.'
const MAX_RECENT = 12

const listeners = new Set<() => void>()
const listCache = new Map<string, { raw: string | null; value: string[] }>()
const EMPTY_LIST: string[] = []

function subscribe(update: () => void) {
  listeners.add(update)
  window.addEventListener('storage', update)
  return () => {
    listeners.delete(update)
    window.removeEventListener('storage', update)
  }
}

function notify() {
  for (const update of listeners) update()
}

function readIdList(key: string): string[] {
  let raw: string | null = null
  try {
    raw = localStorage.getItem(key)
  } catch {
    return EMPTY_LIST
  }
  const hit = listCache.get(key)
  if (hit && hit.raw === raw) return hit.value
  let parsed: string[] = EMPTY_LIST
  if (raw) {
    try {
      const ids: unknown = JSON.parse(raw)
      if (Array.isArray(ids)) parsed = ids.filter((id): id is string => typeof id === 'string')
    } catch {
      parsed = EMPTY_LIST
    }
  }
  listCache.set(key, { raw, value: parsed })
  return parsed
}

function writeIdList(key: string, ids: string[]) {
  const raw = JSON.stringify(ids)
  listCache.set(key, { raw, value: ids })
  try {
    localStorage.setItem(key, raw)
  } catch {
    // Keep memory snapshot when storage is unavailable.
  }
  notify()
}

// The key is the library's own, so what is pinned there is pinned everywhere.
export function usePins(username?: string) {
  const key = PIN_PREFIX + username
  const ids = useSyncExternalStore(
    subscribe,
    () => (username ? readIdList(key) : EMPTY_LIST),
    () => EMPTY_LIST,
  )
  const toggle = useCallback(
    (id: string) => {
      if (!username) return
      const current = readIdList(key)
      const next = current.includes(id) ? current.filter((item) => item !== id) : [...current, id]
      writeIdList(key, next)
    },
    [key, username],
  )
  const set = useMemo(() => new Set(ids), [ids])
  return { ids, set, toggle }
}

// Local launch history so recently started titles surface immediately on Home.
export function useRecentGames(username?: string) {
  const key = RECENT_PREFIX + username
  const ids = useSyncExternalStore(
    subscribe,
    () => (username ? readIdList(key) : EMPTY_LIST),
    () => EMPTY_LIST,
  )
  const record = useCallback(
    (id: string) => {
      if (!username) return
      const current = readIdList(key)
      const next = [id, ...current.filter((item) => item !== id)].slice(0, MAX_RECENT)
      writeIdList(key, next)
    },
    [key, username],
  )
  return { ids, record }
}
