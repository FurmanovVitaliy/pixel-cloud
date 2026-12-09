import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { PadHint } from '../nav/PadHint'

const AUTOPLAY_MS = 5000

const still = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

// ScreenshotCarousel shows one 16:9 image at a time and moves on by itself. It pauses while
// the pointer or the keyboard is on it, while the tab is hidden, and for reduced motion.
export function ScreenshotCarousel({
  images,
  title,
  onChange,
}: {
  images: string[]
  title: string
  onChange?: (index: number) => void
}) {
  const [index, setIndex] = useState(0)
  const [paused, setPaused] = useState(false)
  const [reduced] = useState(still)
  const count = images.length

  const go = useCallback(
    (i: number) => {
      const next = (i + count) % count
      setIndex(next)
      onChange?.(next)
    },
    [count, onChange],
  )

  useEffect(() => {
    if (paused || reduced || count < 2) return
    const timer = window.setTimeout(() => {
      if (!document.hidden) go(index + 1)
    }, AUTOPLAY_MS)
    return () => window.clearTimeout(timer)
  }, [index, paused, reduced, count, go])

  if (count === 0) return null

  return (
    <section
      aria-roledescription="carousel"
      aria-label={`${title} screenshots`}
      onPointerEnter={() => setPaused(true)}
      onPointerLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
      onKeyDown={(e) => {
        if (e.key === 'ArrowRight') go(index + 1)
        else if (e.key === 'ArrowLeft') go(index - 1)
      }}
      className="group relative w-full"
    >
      <div className="relative aspect-video w-full overflow-hidden rounded-[16px] bg-surface shadow-[0_30px_70px_-20px_rgba(0,0,0,0.8)]">
        {images.map((src, i) => (
          <img
            key={src}
            src={src}
            alt={i === index ? `${title}, screenshot ${i + 1} of ${count}` : ''}
            aria-hidden={i !== index}
            // The shown shot and the next one load at once, so the next fades in whole, not as it arrives.
            loading={i === index || i === (index + 1) % count ? 'eager' : 'lazy'}
            className={`absolute inset-0 size-full object-cover transition-[opacity,scale] duration-[900ms] ease-in-out ${
              i === index ? 'scale-100 opacity-100' : 'scale-[1.03] opacity-0'
            }`}
          />
        ))}
        {count > 1 && (
          <>
            <Arrow side="left" onClick={() => go(index - 1)} />
            <Arrow side="right" onClick={() => go(index + 1)} />
          </>
        )}
      </div>

      {count > 1 && (
        // The dots are the page's pad tabs: LT and RT step through them (padNavigation).
        <div className="mt-4 flex items-center justify-center gap-2">
          <PadHint label="LT" />
          <div
            className="flex items-center gap-1.5"
            role="group"
            aria-label="Choose a screenshot"
            data-pad-tabs
            data-pad-keep-focus
          >
            {images.map((src, i) => (
              <button
                key={src}
                type="button"
                aria-label={`Screenshot ${i + 1}`}
                aria-current={i === index}
                data-pad-item
                onClick={() => go(i)}
                className="grid h-6 place-items-center px-0.5"
              >
                <span
                  className={`relative block h-[5px] overflow-hidden rounded-full transition-[width,background-color] duration-500 ease-out-expo ${
                    i === index ? 'w-8 bg-ink/30' : 'w-[5px] bg-ink/35 hover:bg-ink/70'
                  }`}
                >
                  {i === index && (
                    <span
                      key={`${index}-${paused}`}
                      className="absolute inset-y-0 left-0 block w-full origin-left rounded-full bg-ink"
                      style={{
                        animation: paused || reduced ? undefined : `carousel-progress ${AUTOPLAY_MS}ms linear forwards`,
                      }}
                    />
                  )}
                </span>
              </button>
            ))}
          </div>
          <PadHint label="RT" />
        </div>
      )}
    </section>
  )
}

function Arrow({ side, onClick }: { side: 'left' | 'right'; onClick: () => void }) {
  const Icon = side === 'left' ? ChevronLeft : ChevronRight
  return (
    <button
      type="button"
      aria-label={side === 'left' ? 'Previous screenshot' : 'Next screenshot'}
      onClick={onClick}
      className={`absolute top-1/2 ${side === 'left' ? 'left-3' : 'right-3'} grid size-11 -translate-y-1/2 place-items-center rounded-[8px] bg-ground/70 text-ink opacity-0 backdrop-blur-sm transition-[opacity,background-color] duration-200 group-hover:opacity-100 hover:bg-ground/90 focus-visible:opacity-100`}
    >
      <Icon className="size-5" aria-hidden />
    </button>
  )
}
