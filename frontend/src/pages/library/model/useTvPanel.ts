import { useCallback, useEffect, useRef, useState } from 'react'

// The filter panel's slide from the left (FilterPanel, drawer-in).
const PANEL_IN_MS = 340

// useTvPanel is the filter panel's open state. The TV app keeps the toolbar to the search: the
// filters and the order are one panel that the gamepad pulls out past the left edge and pushes back
// past its right one.
export function useTvPanel(tv: boolean) {
  const [panel, setPanel] = useState(false)
  const closePanel = useCallback(() => setPanel(false), [setPanel])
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
  return { panel, setPanel, closePanel, openPanel }
}
