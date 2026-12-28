import { useEffect } from 'react'

// useMenuKeys takes Ctrl+M (the menu) and Ctrl+H (the stream's numbers) before the game gets them, while
// it is on the screen. Ctrl+N and its like are the browser's own: no page hears them.
export function useMenuKeys(on: boolean, onMenu: () => void, onStats?: () => void) {
  useEffect(() => {
    if (!on) return
    const onKey = (e: KeyboardEvent) => {
      if (!e.ctrlKey || e.altKey || e.shiftKey || e.metaKey) return
      const act = e.code === 'KeyM' ? onMenu : e.code === 'KeyH' ? onStats : undefined
      if (!act) return
      e.preventDefault()
      e.stopImmediatePropagation()
      if (!e.repeat) act()
    }
    // Captured: the game's own listener stands on the same window.
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [on, onMenu, onStats])
}
