import { useLayoutEffect, useRef } from 'react'

// iOS pans the visual viewport instead of resizing the layout viewport for the keyboard.
// Leave native pinch zoom alone.
export function useVisualViewport(active = true) {
  const stage = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const view = window.visualViewport
    if (!active || !view) return
    const style = stage.current!.style
    const fit = () => {
      if (view.scale !== 1) return
      style.height = `${view.height}px`
      style.top = `${view.offsetTop}px`
    }
    fit()
    view.addEventListener('resize', fit)
    view.addEventListener('scroll', fit)
    return () => {
      view.removeEventListener('resize', fit)
      view.removeEventListener('scroll', fit)
    }
  }, [active])

  return stage
}
