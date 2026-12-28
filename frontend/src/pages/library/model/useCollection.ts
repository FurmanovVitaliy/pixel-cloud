import { useLayoutEffect, useMemo, useState } from 'react'
import { useLocation } from 'react-router'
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

// Only this tab's most recent library visit. A new player should start on their own game.
let lastGame: { owner: string; id: string } | undefined

function closestRemaining(before: Game[], after: Game[], id: string) {
  const at = before.findIndex((game) => game.id === id)
  const keep = new Set(after.map((game) => game.id))
  for (let distance = 1; at >= 0 && distance < before.length; distance++) {
    for (const other of [before[at + distance], before[at - distance]]) {
      if (other && keep.has(other.id)) return other.id
    }
  }
  return after[0]?.id ?? ''
}

export function useCollection(
  shown: Game[],
  states: Map<string, ReturnType<typeof playState>>,
  play: ReturnType<typeof useCurrentPlay>,
) {
  const { user } = useMe()
  // A game's page leads back to the library with the same search and filters.
  const { search } = useLocation()
  const key = 'pixelcloud.library.pins.' + user?.username
  const [view] = usePreference('view')
  const [density] = usePreference('density')
  const [light] = usePreference('light')
  const [selection, select] = useState(() =>
    lastGame?.owner === key && document.documentElement.dataset.input === 'gamepad' ? lastGame.id : '',
  )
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
  const [previous, setPrevious] = useState(games)
  const selected = selection || play?.gameId
  const index = Math.max(
    0,
    games.findIndex((game) => game.id === selected),
  )
  if (previous !== games) {
    if (games.length) {
      setPrevious(games)
      if (selection && games[index]?.id !== selection) select(closestRemaining(previous, games, selection))
    }
  }
  const id = games[index]?.id
  useLayoutEffect(() => {
    if (id) lastGame = { owner: key, id }
  }, [key, id])
  const way = { library: search }
  return { view, density, light, games, index, current: games[index], select, toggle, pins, states, play, way }
}
