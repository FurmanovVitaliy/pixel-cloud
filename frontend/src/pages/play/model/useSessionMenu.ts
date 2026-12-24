import { useCallback, useEffect, useRef, useState } from 'react'
import type { PadHandoff } from '@/shared/pad/gamepad'
import { suspendPadNavigation } from '@/shared/pad/navigation'

// useSessionMenu is the menu over the game and whose the gamepad is: the game's while it alone is on the
// screen, the page's in the menu and on every screen around the game (covered). A held Start opens the
// menu and closes it. The ref is what the pad loop reads between renders.
export function useSessionMenu() {
  const [open, setOpenState] = useState(false)
  const page = useRef({ open: false, covered: true })
  const setOpen = useCallback((next: boolean) => {
    page.current.open = next && !page.current.covered
    setOpenState(page.current.open)
  }, [])
  const setCovered = useCallback(
    (covered: boolean) => {
      page.current.covered = covered
      if (covered) setOpen(false)
    },
    [setOpen],
  )
  const toggle = useCallback(() => setOpen(!page.current.open), [setOpen])
  const [handoff] = useState<PadHandoff>(() => ({
    toPage: () => page.current.open || page.current.covered,
    onHold: toggle,
  }))
  return { open, setOpen, setCovered, toggle, handoff }
}

// useMenuPad gives the pad to whoever has the screen now.
export function useMenuPad({ open, setCovered }: ReturnType<typeof useSessionMenu>, covered: boolean) {
  const game = !open && !covered
  useEffect(() => setCovered(covered), [covered, setCovered])
  useEffect(() => {
    if (!game) return
    // The control the pad was on before the game took it lets go of the focus: its ring would hang
    // over the picture.
    const el = document.activeElement
    if (el instanceof HTMLElement && el !== document.body) el.blur()
    return suspendPadNavigation()
  }, [game])
}
