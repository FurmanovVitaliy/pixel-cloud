import { useEffect, useRef, useState } from 'react'
import { onTvApp } from '@/shared/lib/tvApp'
import { SLIDES, nextSlide, phoneScreen } from '../model/slides'

// HeroVideos stacks the clips and crossfades to the active one. Only the active clip and
// the next one are loaded. onVideo hears which clip plays, for the light around the frame.
export function HeroVideos({
  active,
  still,
  onVideo,
}: {
  active: number
  still: boolean
  onVideo?: (video: HTMLVideoElement | null) => void
}) {
  const videos = useRef<(HTMLVideoElement | null)[]>([])
  const [phone] = useState(() => phoneScreen())

  useEffect(() => {
    const v = videos.current[active]
    onVideo?.(still ? null : (v ?? null))
    if (still || !v) return
    v.currentTime = 0
    void v.play().catch(() => {})
    const onVisibility = () => (document.hidden ? v.pause() : void v.play().catch(() => {}))
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [active, still, onVideo])

  return (
    <div aria-hidden className="absolute inset-0 overflow-hidden">
      {SLIDES.map((slide, i) => {
        const shown = i === active
        // The TV keeps few posters in its memory (1.3 GB): the one in sight with the next and
        // the last, which is still fading out.
        if (
          onTvApp() &&
          still &&
          !shown &&
          i !== nextSlide(active, SLIDES.length) &&
          nextSlide(i, SLIDES.length) !== active
        )
          return null
        const load = shown || i === nextSlide(active, SLIDES.length)
        const fade = `absolute inset-0 size-full object-cover transition-opacity duration-(--dur-scene) ease-out-expo ${
          shown ? 'opacity-100' : 'opacity-0'
        }`
        return still ? (
          <img key={slide.poster} src={slide.poster} alt="" className={fade} />
        ) : (
          <video
            key={slide.video}
            ref={(el) => {
              videos.current[i] = el
            }}
            src={load ? (phone ? slide.small : slide.video) : undefined}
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
