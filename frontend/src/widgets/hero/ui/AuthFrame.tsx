import type { CSSProperties, ReactNode } from 'react'
import { SLIDES } from '../model/slides'
import { useSlides } from '../model/useSlides'
import { Glow } from '@/shared/ui/Glow'
import { Logo } from '@/shared/ui/Logo'

// AuthFrame: the form straight on the light of the home page's posters, dimmed deep enough to
// read on — no card around it — so the threshold keeps the mood of the home page. The mark stands
// at one height on every one of these screens and every step of a form (14% of the screen down;
// 6% on a phone, whose registration needs the whole height), so going from the login to the
// registration or the password's recovery moves nothing but the form under the title; centring
// each form by its own height made the mark jump between them. A message that appears under the
// form lengthens it downwards. On a screen too short for it the form scrolls, without a bar.
export function AuthFrame({ title, children }: { title: string; children: ReactNode }) {
  const [active] = useSlides()

  return (
    <div className="relative isolate h-dvh overflow-hidden bg-ground">
      <Glow src={SLIDES[active]?.poster} className="scale-[1.25] opacity-60" />
      <div aria-hidden className="absolute inset-0 bg-ground/75" />
      <main className="relative h-full overflow-x-hidden overflow-y-auto px-4">
        <div className="mx-auto w-full max-w-[420px] pt-[max(0px,calc(14dvh-2rem))] pb-4 max-sm:pt-[max(0px,calc(6dvh-2rem))]">
          <div className="rise px-2 py-7 sm:py-8">
            {/* The mark stays where the eye is while one form gives way to another (app/styles/motion.css, swap). */}
            <div className="w-max" style={{ viewTransitionName: 'auth-logo' }}>
              <Logo />
            </div>
            {/* The title may run wider than the form, up to the screen's edge: it breaks only where the
                screen is too narrow for it, not the form. */}
            <h1 className="mt-8 w-max max-w-[calc(100vw-3rem)] text-h1 font-bold tracking-[-0.02em]">{title}</h1>
            <div className="rise mt-5" style={{ '--i': 1 } as CSSProperties}>
              {children}
            </div>
          </div>
        </div>
      </main>
    </div>
  )
}
