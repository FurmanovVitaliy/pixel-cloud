import { useMemo, useState } from 'react'
import { type playState, type useCurrentPlay } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import type { Game } from '@/shared/api/types'
import { usePreference } from '@/shared/lib/interfacePrefs'

export type Collection = ReturnType<typeof useCollection>

function readPins(key: string) {
  try {
    const ids: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
    if (Array.isArray(ids)) return new Set<string>(ids.filter((id) => typeof id === 'string'))
  } catch {
    // Invalid data or a private window. Pinning still works for the open page.
  }
  return new Set<string>()
}

export function useCollection(
  shown: Game[],
  states: Map<string, ReturnType<typeof playState>>,
  play: ReturnType<typeof useCurrentPlay>,
) {
  const { user } = useMe()
  const key = 'pixelcloud.library.pins.' + user?.username
  const [view] = usePreference('view')
  const [density] = usePreference('density')
  const [light] = usePreference('light')
  const [selection, select] = useState('')
  const [record, save] = useState(() => ({ key, pins: readPins(key) }))
  if (record.key !== key) save({ key, pins: readPins(key) })
  const pins = record.pins
  const toggle = (id: string) => {
    const next = new Set(pins)
    if (!next.delete(id)) next.add(id)
    save({ key, pins: next })
    try {
      localStorage.setItem(key, JSON.stringify([...next]))
    } catch {
      /* Memory only. */
    }
  }
  const games = useMemo(() => {
    const pinned = shown.filter((g) => pins.has(g.id))
    const rest = shown.filter((g) => !pins.has(g.id))
    return [...pinned, ...rest]
  }, [pins, shown])
  const index = Math.max(
    0,
    games.findIndex((g) => g.id === (selection || play?.gameId)),
  )
  return { view, density, light, games, index, current: games[index], select, toggle, pins, states, play }
}
