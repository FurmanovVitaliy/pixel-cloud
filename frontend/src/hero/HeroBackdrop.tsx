import { useEffect, useRef } from 'react'
import { onTvApp } from '../tvApp'
import { SLIDES, nextSlide } from './slides'

// HeroVideos stacks the clips and crossfades to the active one. Only the active clip and
// the next one are loaded. ambient renders the same clip enlarged and blurred, as the
// light that spills around the frame.
export function HeroVideos({ active, still, ambient = false }: { active: number; still: boolean; ambient?: boolean }) {
  const videos = useRef<(HTMLVideoElement | null)[]>([])

  useEffect(() => {
    const v = videos.current[active]
    if (still || !v) return
    v.currentTime = 0
    void v.play().catch(() => {})
    const onVisibility = () => (document.hidden ? v.pause() : void v.play().catch(() => {}))
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [active, still])

  const layer = ambient ? 'scale-[1.25] blur-[60px] saturate-[1.4] brightness-[0.6]' : ''

  return (
    <div aria-hidden className="absolute inset-0 overflow-hidden">
      {SLIDES.map((slide, i) => {
        const shown = i === active
        // The TV keeps few posters in its memory (1.3 GB): the blurred light only of the one in
        // sight, the frame that one with the next and the last, which is still fading out.
        if (
          onTvApp() &&
          still &&
          !shown &&
          (ambient || (i !== nextSlide(active, SLIDES.length) && nextSlide(i, SLIDES.length) !== active))
        )
          return null
        // The ambient layer only ever plays the active clip.
        const load = shown || (!ambient && i === nextSlide(active, SLIDES.length))
        const fade = `absolute inset-0 size-full object-cover transition-opacity duration-[1400ms] ease-out-expo ${
          shown ? 'opacity-100' : 'opacity-0'
        } ${layer}`
        return still ? (
          <img key={slide.poster} src={slide.poster} alt="" className={fade} />
        ) : (
          <video
            key={slide.video}
            ref={(el) => {
              videos.current[i] = el
            }}
            src={load ? slide.video : undefined}
            poster={slide.poster}
            muted
            playsInline
            loop
            preload={load ? 'auto' : 'none'}
            className={fade}
          />
        )
      })}
    </div>
  )
}
