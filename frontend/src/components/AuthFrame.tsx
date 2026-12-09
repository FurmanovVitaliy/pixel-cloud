import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { HeroVideos } from '../hero/HeroBackdrop'
import { useSlides } from '../hero/useSlides'
import { Logo } from './Logo'

// AuthFrame: the form straight on the home page's clips, blurred into coloured light and dimmed
// deep enough to read on — no card around it — so the threshold keeps the mood of the
// home page without showing the clips' low resolution. The form
// fits one screen and stands in its middle, placed by its height as first drawn: a message that
// appears under the form later lengthens it downwards instead of moving every field. A new step
// of a form (`step`) is placed anew. On a screen too short for it the card scrolls, without a bar.
export function AuthFrame({ title, step, children }: { title: string; step?: string; children: ReactNode }) {
  const [active, , still] = useSlides()
  const card = useRef<HTMLDivElement>(null)
  const [top, setTop] = useState<number | null>(null)

  useLayoutEffect(() => {
    const place = () => card.current && setTop(Math.max(16, (window.innerHeight - card.current.offsetHeight) / 2))
    place()
    window.addEventListener('resize', place)
    return () => window.removeEventListener('resize', place)
  }, [step])

  return (
    <div className="relative isolate h-dvh overflow-hidden bg-ground">
      <HeroVideos active={active} still={still} ambient />
      <div aria-hidden className="absolute inset-0 bg-ground/75" />
      <main className="relative h-full overflow-x-hidden overflow-y-auto px-4">
        <div
          className="mx-auto w-full max-w-[420px] pb-4"
          style={{ paddingTop: top ?? 16, visibility: top === null ? 'hidden' : undefined }}
        >
          <div ref={card} className="rise px-2 py-7 sm:py-8">
            <Logo />
            <h1 className="mt-8 text-h1 font-bold tracking-[-0.02em]">{title}</h1>
            <div className="rise mt-5" style={{ '--i': 1 } as CSSProperties}>
              {children}
            </div>
          </div>
        </div>
      </main>
    </div>
  )
}
