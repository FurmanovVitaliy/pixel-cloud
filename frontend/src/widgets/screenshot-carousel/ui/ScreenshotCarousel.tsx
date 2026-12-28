import { ChevronLeft, ChevronRight } from 'lucide-react'
import { ViewTransition, useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { keepLoaded, pictureLoaded } from '@/entities/game'
import { useSwipe } from '@/shared/lib/useSwipe'
import { usePad } from '@/shared/pad/bindings'
import { PadHint } from '@/shared/pad/PadHint'
import { usePageSettled } from '@/shared/lib/pageMotion'
import { reducedMotion } from '@/shared/lib/reducedMotion'

const AUTOPLAY_MS = 5000
// A swipe past this share of the frame, or a flick this fast, turns the screenshot.
const TURN_SHARE = 0.2
const FLICK_PX_PER_MS = 0.35
// --dur-crossfade: how long a shot takes to come up.
const FADE_MS = 900
// The gap between two shots side by side under the finger, and their way to rest once it lifts.
const GAP_PX = 16
const SETTLE = 'transform var(--dur-4) var(--ease-nav)'

// ScreenshotCarousel shows one 16:9 image at a time and moves on by itself. It pauses while
// the pointer or the keyboard is on it, while the tab is hidden, and for reduced motion.
// Only the shown shot, the one fading out and its two neighbours are in the page: each is a
// full-size picture held decoded, and a tablet that opened a few games with all ten of them ran
// out of memory and reloaded the site. The neighbours and the timer wait until the page has
// come in (usePageSettled), so the slide does not share its frames with them.
export function ScreenshotCarousel({
  images,
  title,
  // The shot it opens on, for a carousel that comes back to its place.
  start = 0,
  onChange,
  // The library cover flies into this frame. Other cards stay in the page snapshot.
  transitionName,
  // That cover's picture. It stays in the frame until the first shot is here: the move from the library
  // never waits for a full-size picture from the network.
  cover,
}: {
  images: string[]
  title: string
  start?: number
  onChange?: (index: number) => void
  transitionName?: string
  cover?: string
}) {
  const [index, setIndex] = useState(start)
  // The shot shown before, kept while it fades out.
  const [last, setLast] = useState(start)
  const settled = usePageSettled()
  const [paused, setPaused] = useState(false)
  const [reduced] = useState(reducedMotion)
  const count = images.length
  // The shot it opens on shows at once when it has been here before. Otherwise it comes up over the cover,
  // once the page has come in: its decoding and its fade would take frames from the move.
  const [opening] = useState(images[start])
  const [warm] = useState(() => pictureLoaded(opening))
  const [arrived, setArrived] = useState(false)
  const open = warm || (arrived && settled)
  const [covered, setCovered] = useState(!!cover)
  useEffect(() => {
    if (!open || !settled) return
    const timer = window.setTimeout(() => setCovered(false), FADE_MS)
    return () => window.clearTimeout(timer)
  }, [open, settled])
  // A swipe moves the shots straight under the finger; after it the frame shows the new one at
  // once, without the cross-fade the timer and the dots use.
  const [instant, setInstant] = useState(false)
  const frame = useRef<HTMLDivElement>(null)
  const box = useRef<HTMLElement>(null)
  // What is left of the shown shot's time. A pause keeps it, so the shot and its dot carry on
  // from there instead of starting over.
  const left = useRef(AUTOPLAY_MS)

  const go = useCallback(
    (i: number) => {
      const next = (i + count) % count
      setLast(index)
      setIndex(next)
      onChange?.(next)
    },
    [count, onChange, index],
  )
  const kept = (i: number) => {
    const ahead = (i - index + count) % count
    return i === index || i === last || (settled && (ahead === 1 || ahead === count - 1))
  }

  // The shot a swipe brought in is current now: the inline places go, with no transition, and the
  // frame's own fade is back for the next turn.
  useLayoutEffect(() => {
    if (!instant) return
    for (const img of shots(frame.current)) img.removeAttribute('style')
    const f = requestAnimationFrame(() => setInstant(false))
    return () => cancelAnimationFrame(f)
  }, [instant])

  // Under the finger: the shown shot and the one it uncovers (the next to the left, the previous to
  // the right) lie side by side and follow it.
  const place = (dx: number, transition: string) => {
    const imgs = shots(frame.current)
    const w = frame.current?.offsetWidth ?? 1
    const side = dx < 0 ? 1 : -1
    const near = shotAt(frame.current, (index + side + count) % count)
    const cur = shotAt(frame.current, index)
    if (!cur || !near) return
    for (const img of imgs) if (img !== cur && img !== near) img.removeAttribute('style')
    cur.style.cssText = `transition:${transition};transform:translate3d(${dx}px,0,0);opacity:1;scale:1`
    near.style.cssText = `transition:${transition};transform:translate3d(${dx + side * (w + GAP_PX)}px,0,0);opacity:1;scale:1`
  }
  const swipe = useSwipe({
    onStart: () => setPaused(true),
    onMove: (dx) => place(dx, 'none'),
    onEnd: (dx, v) => {
      const w = frame.current?.offsetWidth ?? 1
      const turn = Math.abs(dx) > w * TURN_SHARE || (Math.abs(v) > FLICK_PX_PER_MS && Math.sign(v) === Math.sign(dx))
      const side = dx < 0 ? 1 : -1
      const cur = shotAt(frame.current, index)
      const done = () => {
        if (turn) go(index + side)
        setInstant(true)
        setPaused(false)
      }
      if (reduced || !cur) return done()
      place(turn ? -side * (w + GAP_PX) : 0, SETTLE)
      // The move ends on transitionend; a timer stands in if the browser drops it.
      let ended = false
      const finish = () => {
        if (ended) return
        ended = true
        cur.removeEventListener('transitionend', finish)
        done()
      }
      cur.addEventListener('transitionend', finish)
      window.setTimeout(finish, 400)
    },
  })

  // A new shot gets the full time. This runs before the timer below starts.
  useEffect(() => {
    left.current = AUTOPLAY_MS
  }, [index])

  useEffect(() => {
    if (!settled || paused || reduced || count < 2) return
    const start = performance.now()
    const timer = window.setTimeout(() => {
      if (!document.hidden) go(index + 1)
    }, left.current)
    return () => {
      window.clearTimeout(timer)
      left.current = Math.max(0, left.current - (performance.now() - start))
    }
  }, [index, paused, reduced, count, go, settled])

  // LT and RT of the gamepad turn the screenshots; the focus stays where it is.
  usePad(box, count > 1 ? { lt: () => go(index - 1), rt: () => go(index + 1) } : null, { hold: true })

  if (count === 0) return null

  return (
    <section
      ref={box}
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
      className="group relative w-full min-w-0 max-w-full"
    >
      <HeroFrame name={transitionName}>
        <div
          ref={frame}
          {...(count > 1 ? swipe : {})}
          // The page keeps its vertical scroll here; the frame takes the sideways swipe.
          className="relative aspect-video w-full touch-pan-y overflow-hidden rounded-[16px] bg-surface shadow-[0_30px_70px_-20px_rgba(0,0,0,0.8)]"
          style={
            covered && cover && index === last
              ? { background: `center / cover url(${JSON.stringify(cover)})` }
              : undefined
          }
        >
          {images.map((src, i) =>
            kept(i) ? (
              <img
                key={src}
                src={src}
                alt={i === index ? `${title}, screenshot ${i + 1} of ${count}` : ''}
                aria-hidden={i !== index}
                // The neighbours load ahead, so the next shot fades in whole, not as it arrives.
                decoding="async"
                fetchPriority={i === index ? 'high' : 'low'}
                data-shot={i}
                draggable={false}
                // Without a handler here React holds the whole move until the picture has loaded.
                onLoad={() => {
                  keepLoaded(src)
                  if (src === opening) setArrived(true)
                }}
                className={`absolute inset-0 size-full object-cover select-none ${instant ? 'transition-none' : 'transition-[opacity,scale] duration-(--dur-crossfade) ease-in-out'} ${
                  i !== index
                    ? 'scale-[1.03] opacity-0'
                    : open || src !== opening
                      ? 'scale-100 opacity-100'
                      : 'scale-100 opacity-0'
                }`}
              />
            ) : null,
          )}
          {count > 1 && (
            <>
              <Arrow side="left" onClick={() => go(index - 1)} />
              <Arrow side="right" onClick={() => go(index + 1)} />
            </>
          )}
        </div>
      </HeroFrame>

      {count > 1 && (
        <div className="mt-4 flex items-center justify-center gap-2">
          <PadHint label="LT" />
          <div className="flex items-center gap-1.5" role="group" aria-label="Choose a screenshot" data-pad-skip>
            {images.map((src, i) => (
              <button
                key={src}
                type="button"
                aria-label={`Screenshot ${i + 1}`}
                aria-current={i === index}
                onClick={() => go(i)}
                className="relative grid h-6 place-items-center px-1.5 before:absolute before:inset-x-0 before:-inset-y-2.5"
              >
                <span
                  className={`relative block h-[5px] overflow-hidden rounded-full transition-[width,background-color] duration-(--dur-slow) ease-out-expo ${
                    i === index ? 'w-8 bg-ink/30' : 'w-[5px] bg-ink/35 hover:bg-ink/70'
                  }`}
                >
                  {i === index && (
                    // A pause holds the bar where it is, so it still shows how much of the shot is left.
                    <span
                      key={`${index}-${settled}`}
                      data-progress
                      className="absolute inset-y-0 left-0 block w-full origin-left rounded-full bg-ink"
                      style={
                        reduced || !settled
                          ? undefined
                          : {
                              animation: `carousel-progress ${AUTOPLAY_MS}ms linear forwards`,
                              animationPlayState: paused ? 'paused' : 'running',
                            }
                      }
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

function shots(frame: HTMLElement | null): HTMLElement[] {
  return frame ? Array.from(frame.querySelectorAll<HTMLElement>('[data-shot]')) : []
}

function shotAt(frame: HTMLElement | null, i: number): HTMLElement | null {
  return frame?.querySelector<HTMLElement>(`[data-shot="${i}"]`) ?? null
}

// Without a name the frame is ordinary. With one, it is the place the library cover lands.
function HeroFrame({ name, children }: { name?: string; children: ReactNode }) {
  if (!name) return children
  return (
    <ViewTransition name={name} share="hero" default="none" enter="none" exit="none" update="none">
      {children}
    </ViewTransition>
  )
}

function Arrow({ side, onClick }: { side: 'left' | 'right'; onClick: () => void }) {
  const Icon = side === 'left' ? ChevronLeft : ChevronRight
  return (
    <button
      type="button"
      aria-label={side === 'left' ? 'Previous screenshot' : 'Next screenshot'}
      // The pad turns the screenshots with LT and RT; the d-pad passes over the arrows.
      data-pad-skip
      onClick={onClick}
      className={`absolute top-1/2 ${side === 'left' ? 'left-3' : 'right-3'} grid size-(--btn) -translate-y-1/2 place-items-center rounded-(--btn-corner) [corner-shape:superellipse(1.5)] before:absolute before:inset-(--reach) bg-ground/70 text-ink opacity-0 backdrop-blur-sm transition-[opacity,background-color] duration-(--dur-2) group-hover:opacity-100 hover:bg-ground/90 focus-visible:opacity-100`}
    >
      <Icon className="size-5" aria-hidden />
    </button>
  )
}
