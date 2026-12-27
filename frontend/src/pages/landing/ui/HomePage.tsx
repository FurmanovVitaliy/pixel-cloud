import { ArrowRight, Gamepad2 } from 'lucide-react'
import { useState, type CSSProperties } from 'react'
import { Navigate } from 'react-router'
import { useMe } from '@/entities/viewer'
import { useRegistration } from '@/features/auth'
import { Glow } from '@/shared/ui/Glow'
import { ButtonLink } from '@/shared/ui'
import { HeroVideos, useSlides, SLIDE_MS, SLIDES } from '@/widgets/hero'
import { usePageIntent } from '@/shared/lib/pageIntent'
import { PLAY_ASK, resumable } from '@/features/play'
import { reducedMotion } from '@/shared/lib/reducedMotion'

// The site's first page for a guest. A player's first page is their library.
export function HomePage() {
  const { user } = useMe()
  if (user === undefined) {
    return <div className="h-dvh overflow-hidden bg-ground" />
  }
  if (user) {
    return <Navigate to="/library" replace />
  }
  return <GuestLanding />
}

function GuestLanding() {
  const { user } = useMe()
  const { inviteRequired } = useRegistration()
  const [active, setActive, still] = useSlides()
  const [reduced] = useState(reducedMotion)
  const resume = user ? resumable() : null
  const pageIntent = usePageIntent()
  // The clip in the frame, whose light spills around it.
  const [clip, setClip] = useState<HTMLVideoElement | null>(null)

  return (
    <div className="hero-stage relative isolate h-dvh overflow-hidden bg-ground">
      {/* Ambient light around the frame. The bar is the shell's, over the top of this stage. */}
      <Glow src={SLIDES[active]?.poster} video={clip} className="scale-[1.25] opacity-60" />
      <div aria-hidden className="absolute inset-0 bg-ground/35" />

      <div className="hero-frame overflow-hidden rounded-[clamp(14px,1.6vw,24px)] shadow-[0_40px_120px_-30px_rgba(0,0,0,0.9)] ring-1 ring-white/6">
        <HeroVideos active={active} still={still} onVideo={setClip} />
        <div className="absolute inset-0 hidden bg-[linear-gradient(90deg,color-mix(in_srgb,var(--color-ground)_82%,transparent)_0%,color-mix(in_srgb,var(--color-ground)_45%,transparent)_45%,color-mix(in_srgb,var(--color-ground)_5%,transparent)_100%)] wide:block" />
        <div className="absolute inset-x-0 bottom-0 hidden h-1/3 bg-[linear-gradient(0deg,color-mix(in_srgb,var(--color-ground)_75%,transparent),transparent)] wide:block" />
        {/* Narrow: the words stand in the middle of the frame; the shade is deepest under them and
            at the foot (the clip's name), and lifts toward the top, so the clip shows above them. */}
        <div className="absolute inset-0 bg-[linear-gradient(0deg,color-mix(in_srgb,var(--color-ground)_85%,transparent)_0%,color-mix(in_srgb,var(--color-ground)_70%,transparent)_35%,color-mix(in_srgb,var(--color-ground)_60%,transparent)_60%,color-mix(in_srgb,var(--color-ground)_25%,transparent)_85%,color-mix(in_srgb,var(--color-ground)_15%,transparent)_100%)] wide:hidden" />
      </div>

      {/* The words, inside the frame and centred top to bottom: on its left on wide screens, where
          they start on the bar's content edge (--nav-edge), under the logo. */}
      <div className="absolute top-[var(--top)] left-[var(--m)] z-10 flex h-[var(--fh)] w-[var(--fw)] flex-col">
        <main className="flex min-h-0 flex-1 items-center px-5 py-4 sm:px-10 wide:pr-[5%] wide:pl-[calc(var(--nav-edge)-var(--m))]">
          <div className="max-w-[620px]">
            <h1 className="rise text-[clamp(1.9rem,min(8vw,7dvh),5rem)] wide:text-[clamp(1.9rem,min(4.6vw,8.5dvh),5rem)] leading-[0.98] font-bold tracking-[-0.03em] text-balance">
              Your games, on&nbsp;any&nbsp;screen.
            </h1>
            <p
              style={{ '--i': 1 } as CSSProperties}
              className="rise mt-[min(1.25rem,2.5dvh)] max-w-[46ch] text-[clamp(14px,min(4vw,2.3dvh),19px)] leading-relaxed text-ink/80 wide:text-[clamp(14px,min(1.25vw,2.6dvh),19px)]"
            >
              PixelCloud streams the games installed in the cloud straight into this browser. Pick one, connect a
              gamepad, play.
            </p>

            <div
              style={{ '--i': 2 } as CSSProperties}
              className="rise mt-[min(2rem,4dvh)] flex flex-wrap items-center gap-3"
            >
              {user ? (
                <>
                  {resume ? (
                    <ButtonLink to={`/session/${resume.gameId}`} state={PLAY_ASK}>
                      <Gamepad2 className="size-5" aria-hidden /> Back to your game
                    </ButtonLink>
                  ) : (
                    <ButtonLink to="/library" {...pageIntent('/library')}>
                      Open the library <ArrowRight className="size-5" aria-hidden />
                    </ButtonLink>
                  )}
                  {resume && (
                    <ButtonLink to="/library" {...pageIntent('/library')} variant="ghost" className="max-sm:px-0">
                      Library
                    </ButtonLink>
                  )}
                </>
              ) : (
                <>
                  <ButtonLink to="/login">Log in</ButtonLink>
                  {/* On a phone it wraps under the pill: its words start on the pill's edge. */}
                  <ButtonLink to="/register" variant="ghost" className="max-sm:px-0">
                    Create an account
                  </ButtonLink>
                </>
              )}
            </div>
            {!user && user !== undefined && (
              <p
                style={{ '--i': 3 } as CSSProperties}
                className="rise mt-[min(1.25rem,2.5dvh)] text-[14px] text-ink/75"
              >
                {inviteRequired
                  ? 'Accounts are for people the owner of the PC invited.'
                  : 'Anyone can create an account.'}
              </p>
            )}
          </div>
        </main>

        <footer className="grid grid-cols-[1fr_auto_1fr] items-center gap-4 px-5 pb-[min(1.5rem,3dvh)] sm:px-10 wide:pr-[5%] wide:pl-[calc(var(--nav-edge)-var(--m))]">
          <p className="truncate text-[13px] font-medium tracking-[0.02em] text-ink/70" aria-live="polite">
            {SLIDES[active]?.game}
          </p>
          <div className="flex items-center" role="group" aria-label="Background clips">
            {SLIDES.map((s, i) => (
              <button
                key={s.video}
                type="button"
                onClick={() => setActive(i)}
                aria-label={`Show ${s.game}`}
                aria-current={i === active}
                className="group relative grid h-8 place-items-center px-1.5 before:absolute before:inset-x-0 before:-inset-y-1.5"
              >
                {/* The clip in the frame fills its dot as it plays, as the screenshots' carousel does. The
                    button reaches a finger's height past its dot (before:). */}
                <span
                  className={`relative block h-[5px] overflow-hidden rounded-full transition-[width,background-color] duration-(--dur-slow) ease-out-expo ${
                    i === active ? 'w-8 bg-ink/30' : 'w-[5px] bg-ink/45 group-hover:bg-ink/80'
                  }`}
                >
                  {i === active && (
                    <span
                      key={active}
                      className="absolute inset-y-0 left-0 block w-full origin-left rounded-full bg-ink"
                      style={{ animation: reduced ? undefined : `carousel-progress ${SLIDE_MS}ms linear forwards` }}
                    />
                  )}
                </span>
              </button>
            ))}
          </div>
          <span />
        </footer>
      </div>
    </div>
  )
}
