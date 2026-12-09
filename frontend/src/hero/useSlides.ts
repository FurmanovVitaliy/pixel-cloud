import { useEffect, useState } from 'react'
import { onTvApp } from '../tvApp'
import { SLIDE_MS, SLIDES, nextSlide } from './slides'

const prefersStill = () =>
  window.matchMedia('(prefers-reduced-motion: reduce)').matches ||
  // Save data on phones: a poster instead of several MB of video.
  (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData === true ||
  // A TV decodes two clips on its CPU: 3 of its 4 cores, and the page stopped answering.
  onTvApp()

// useSlides advances the clips on a timer; it holds still while the tab is hidden.
export function useSlides(): [number, (i: number) => void, boolean] {
  const [active, setActive] = useState(0)
  const [still] = useState(prefersStill)
  useEffect(() => {
    const timer = window.setTimeout(() => {
      if (!document.hidden) setActive((i) => nextSlide(i, SLIDES.length))
    }, SLIDE_MS)
    return () => window.clearTimeout(timer)
  }, [active])
  return [active, setActive, still]
}
