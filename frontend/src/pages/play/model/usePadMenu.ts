import { useEffect, useRef, useState } from 'react'
import type { PadHandoff } from '@/shared/pad/gamepad'
import { suspendPadNavigation } from '@/shared/pad/navigation'

// usePadMenu is the hand-off of the pad between the game and the controls above it: a held Start
// takes the pad from the game to the controls, and gives it back. The ref is what the pad loop
// reads between renders.
export function usePadMenu() {
  const [open, setOpenState] = useState(false)
  const ref = useRef(false)
  const setOpen = (next: boolean) => {
    ref.current = next
    setOpenState(next)
  }
  const [handoff] = useState<PadHandoff>(() => ({
    toPage: () => ref.current,
    onHold: () => {
      ref.current = !ref.current
      setOpenState(ref.current)
    },
  }))
  return { open, setOpen, setOpenState, ref, handoff }
}

// usePadMenuPhase follows the session's phase: while the game streams the pad is the game's;
// around it, and while a held Start opened the controls, the pad walks the page's buttons.
export function usePadMenuPhase(menu: ReturnType<typeof usePadMenu>, phase: string) {
  const { open, setOpenState, ref } = menu
  useEffect(() => (phase === 'streaming' && !open ? suspendPadNavigation() : undefined), [phase, open])
  // The control the pad was on before the game took it (Leave, while the game connected) lets go
  // of the focus: its ring would hang over the picture.
  useEffect(() => {
    if (phase !== 'streaming' || open) return
    const el = document.activeElement
    if (el instanceof HTMLElement && el !== document.body) el.blur()
  }, [phase, open])
  // A new phase starts with the pad on the game.
  const [menuPhase, setMenuPhase] = useState(phase)
  if (phase !== menuPhase) {
    setMenuPhase(phase)
    if (open) setOpenState(false)
  }
  useEffect(() => {
    ref.current = open
  }, [open, ref])
  const resume = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (open) resume.current?.focus({ preventScroll: true })
  }, [open])
  return resume
}
