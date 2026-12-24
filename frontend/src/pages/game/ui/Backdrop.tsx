import { useEffect, useRef, type RefObject } from 'react'
import { sized } from '@/shared/api/games'
import { usePageSettled } from '@/shared/lib/pageMotion'
import { FadeImage } from '@/shared/ui/FadeImage'
import { Glow } from '@/shared/ui/Glow'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import './backdrop.css'

// Behind the page: one still picture of the game, quiet, at the top, and the light the shown screenshot
// spills around itself. shots is the place of the carousel: the light stands about its middle.
export function Backdrop({
  picture,
  light,
  shots,
}: {
  picture?: string
  light?: string
  shots: RefObject<HTMLElement | null>
}) {
  const box = useRef<HTMLDivElement>(null)
  // The light shows once the page has come in: drawn during the slide, its picture and its mask took
  // frames from the move.
  const settled = usePageSettled()
  // After every render, as a part that comes or goes moves the carousel without resizing it.
  useEffect(() => {
    const back = box.current
    const frame = shots.current
    if (!back || !frame) return
    const place = () => {
      const from = back.getBoundingClientRect()
      const at = frame.getBoundingClientRect()
      back.style.setProperty('--x', at.left + at.width / 2 - from.left + 'px')
      back.style.setProperty('--y', at.top + at.height / 2 - from.top + 'px')
    }
    place()
    // Both are held here: the last call may come when the page is already taken down.
    const observer = new ResizeObserver(place)
    observer.observe(back)
    observer.observe(frame)
    return () => observer.disconnect()
  })
  return (
    <div ref={box} className="game-back" aria-hidden>
      <ReticleGrid className="game-back-grid" />
      {picture && (
        <div className="game-back-picture">
          <FadeImage src={picture} />
        </div>
      )}
      {light && settled && (
        <div className="game-back-light">
          <Glow src={sized(light, 'screenshot_med')} width={12} saturate={1.25} fade={900} />
        </div>
      )}
    </div>
  )
}
