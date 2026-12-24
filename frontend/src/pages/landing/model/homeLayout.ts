import { useEffect, useRef, useState } from 'react'

// How Home is laid out on a screen. The page and its styles both read this one answer, so what is
// mounted and where it stands never disagree.
//   columns    the game, the wires, the journal over the achievements
//   tall       a tablet held upright: the game, the shelf, then the two blocks side by side
//   phone      one column; the two blocks are tiles that open over the page
//   phone-low  the same on a short screen: the tiles shrink to two words beside the label
//   side       a phone on its side or a low window: the game beside the shelf
export type HomeLayout = 'columns' | 'tall' | 'phone' | 'phone-low' | 'side'

export function layoutFor(width: number, height: number): HomeLayout {
  if (width > height) return width >= 900 && height > 560 ? 'columns' : 'side'
  if (width >= 700 && height >= 900) return 'tall'
  return height >= 1.8 * Math.min(width, 420) ? 'phone' : 'phone-low'
}

// Two blocks stand on the page itself; elsewhere they open over it.
export const hasBlocks = (layout: HomeLayout) => layout === 'columns' || layout === 'tall'

// How many covers the shelf shows at once.
export const shelfSize = (layout: HomeLayout) => (layout === 'tall' ? 7 : layout === 'columns' ? 5 : 4)

const screenLayout = () => layoutFor(window.innerWidth, window.innerHeight)

// The on-screen keyboard takes its height from the page. The layout of the moment before stays while
// it is up: another one would unmount the note being written.
export function useHomeLayout() {
  const stage = useRef<HTMLDivElement>(null)
  const [layout, setLayout] = useState(screenLayout)
  useEffect(() => {
    let held: { width: number; height: number } | null = null
    const fit = () => {
      if (held && window.innerWidth === held.width && window.innerHeight < held.height) return
      held = null
      stage.current?.style.removeProperty('--vh')
      setLayout(screenLayout())
    }
    const hold = (event: FocusEvent) => {
      if (held || !(event.target as Element).matches('input, textarea')) return
      if (!window.matchMedia('(pointer: coarse)').matches) return
      held = { width: window.innerWidth, height: window.innerHeight }
      stage.current?.style.setProperty('--vh', held.height / 100 + 'px')
    }
    window.addEventListener('resize', fit)
    document.addEventListener('focusin', hold)
    document.addEventListener('focusout', fit)
    return () => {
      window.removeEventListener('resize', fit)
      document.removeEventListener('focusin', hold)
      document.removeEventListener('focusout', fit)
    }
  }, [])
  return { stage, layout }
}
