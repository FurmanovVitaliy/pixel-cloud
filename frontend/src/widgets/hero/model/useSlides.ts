import { useEffect, useState } from 'react'
import { onTvApp } from '@/shared/lib/tvApp'
import { SLIDE_MS, SLIDES, nextSlide } from './slides'
import { reducedMotion } from '@/shared/lib/reducedMotion'

const prefersStill = () =>
  reducedMotion() ||
  // Save data on phones: a poster instead of several MB of video.
  (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData === true ||
  // A TV decodes two clips on its CPU: 3 of its 4 cores, and the page stopped answering.
  onTvApp()

// useSlides advances the clips on a timer; a turn that falls while the tab is hidden waits for
// the tab to show again (it was skipped, and the clips stood still from then on).
export function useSlides(): [number, (i: number) => void, boolean] {
  const [active, setActive] = useState(0)
  const [still] = useState(prefersStill)
  useEffect(() => {
    const advance = () => setActive((i) => nextSlide(i, SLIDES.length))
    const onVisibility = () => {
      if (!document.hidden) advance()
    }
    const timer = window.setTimeout(() => {
      if (document.hidden) document.addEventListener('visibilitychange', onVisibility)
      else advance()
    }, SLIDE_MS)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [active])
  return [active, setActive, still]
}
