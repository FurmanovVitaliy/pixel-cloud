import { SORTS, type SortKey } from './library'

// The player's last sort stays in this browser: the library opens sorted the same way next time.
const SORT_KEY = 'pixelcloud.library.sort'

export function storedSort(): SortKey | null {
  try {
    const v = localStorage.getItem(SORT_KEY)
    return SORTS.some((s) => s.key === v) ? (v as SortKey) : null
  } catch {
    return null
  }
}

export function storeSort(sort: SortKey) {
  try {
    localStorage.setItem(SORT_KEY, sort)
  } catch {
    // A browser without storage sorts by name next time.
  }
}

// "My games" or "All games" stays picked the same way: the way back from a game (Leave, B) and
// the bar open the library without it in the address.
const SHOW_KEY = 'pixelcloud.library.show'
export type Show = 'mine' | 'all'

export function storedShow(): Show | null {
  try {
    const v = localStorage.getItem(SHOW_KEY)
    return v === 'mine' || v === 'all' ? v : null
  } catch {
    return null
  }
}

export function storeShow(show: Show) {
  try {
    localStorage.setItem(SHOW_KEY, show)
  } catch {
    // A browser without storage opens on the player's own games next time.
  }
}

// Whether the library last showed the My/All switch (a linked, visible Steam library with games):
// while the catalog loads, the skeleton keeps the switch's row, so the covers do not jump down
// when it arrives.
const SWITCH_KEY = 'pixelcloud.library.switch'

export function storedSwitch(): boolean {
  try {
    return localStorage.getItem(SWITCH_KEY) === '1'
  } catch {
    return false
  }
}

export function storeSwitch(shown: boolean) {
  try {
    localStorage.setItem(SWITCH_KEY, shown ? '1' : '0')
  } catch {
    // A browser without storage draws the skeleton without the row; the covers move once.
  }
}
