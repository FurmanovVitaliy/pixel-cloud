import { useSyncExternalStore } from 'react'

const defaults = { sounds: 'On', haptics: 'On', grid: 'Reactive', view: 'Reel', density: 'Balanced', light: 'Soft' }
type Preference = keyof typeof defaults
const listeners = new Set<() => void>()
const key = (name: Preference) => 'pixelcloud.ui.' + name

function subscribe(update: () => void) {
  listeners.add(update)
  window.addEventListener('storage', update)
  return () => {
    listeners.delete(update)
    window.removeEventListener('storage', update)
  }
}

// Gamepad feedback runs outside React. Keep its reads synchronous, even when storage is blocked.
const memory = new Map<Preference, string>()

export function preference(name: Preference) {
  try {
    return memory.get(name) ?? localStorage.getItem(key(name)) ?? defaults[name]
  } catch {
    return memory.get(name) ?? defaults[name]
  }
}

export function usePreference(name: Preference) {
  const value = useSyncExternalStore(subscribe, () => preference(name))
  return [
    value,
    (next: string) => {
      try {
        localStorage.setItem(key(name), next)
        memory.delete(name)
      } catch {
        memory.set(name, next)
      }
      for (const update of listeners) update()
    },
  ] as const
}
