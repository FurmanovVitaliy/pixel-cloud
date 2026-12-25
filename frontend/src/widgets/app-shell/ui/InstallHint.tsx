import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { EllipsisVertical, Share } from 'lucide-react'
import { useModalFocus } from '@/shared/lib/useModalFocus'
import { Button } from '@/shared/ui'

// Chrome's own install prompt; not in the DOM typings.
type InstallPrompt = Event & { prompt: () => Promise<void> }

const DISMISSED_KEY = 'pixelcloud.install-hint-dismissed'
let dismissedInMemory = false

function wasDismissed(): boolean {
  try {
    return sessionStorage.getItem(DISMISSED_KEY) === '1'
  } catch {
    return dismissedInMemory
  }
}

function markDismissed() {
  try {
    sessionStorage.setItem(DISMISSED_KEY, '1')
  } catch {
    dismissedInMemory = true
  }
}

function installed() {
  return (
    window.matchMedia('(display-mode: standalone)').matches ||
    window.matchMedia('(display-mode: fullscreen)').matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true
  )
}

// Every browser on an iPhone or iPad is Safari underneath and adds to the home screen from
// its Share sheet; an iPad asks for a desktop site, so it is told apart by its touch points.
function apple() {
  return (
    /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  )
}

// Safari on an iPhone keeps its menu at the foot of the screen; every other browser here
// keeps Share or ⋮ at the top right, where the arrow points.
function menuBelow() {
  return /iPhone|iPod/.test(navigator.userAgent) && !/CriOS|FxiOS|EdgiOS/.test(navigator.userAgent)
}

// How far from the screen's right edge the browser's button stands, as the browsers lay out
// their bars (seen on an iPad): Share is third from the right on an iPad, in the
// address bar on an iPhone; ⋮ is in the corner on Android.
function buttonFromRight() {
  if (!apple()) return 24
  return /iPhone|iPod/.test(navigator.userAgent) ? 36 : 132
}

// A hand-drawn arrow with a loop, rising from the window to the browser's button above the
// page: a dashed light line over an ember shadow, drawn once. Its tip stands 16 px in from the
// drawing's right edge.
function Arrow() {
  const line = 'M3 66 C12 64 19 57 21 49 C23 40 14 35 9 42 C4 50 14 57 26 51 C36 46 39 32 37 12'
  const tip = 'M30 16 L36.5 2 L44 15 Z'
  // The line is dashed; a solid copy drawing itself in a mask reveals it.
  return (
    <svg
      viewBox="0 0 48 70"
      className="fixed top-2 h-[96px] w-[66px]"
      style={{ right: Math.max(4, buttonFromRight() - 16) }}
      aria-hidden
    >
      <mask id="install-arrow-draw" maskUnits="userSpaceOnUse" x="0" y="0" width="48" height="70">
        <path
          d={line}
          pathLength={1}
          className="draw-in"
          fill="none"
          stroke="#fff"
          strokeWidth={6}
          strokeLinecap="round"
        />
        <path
          d={line}
          transform="translate(2 2)"
          pathLength={1}
          className="draw-in"
          fill="none"
          stroke="#fff"
          strokeWidth={6}
          strokeLinecap="round"
        />
      </mask>
      <g mask="url(#install-arrow-draw)">
        <path
          d={line}
          transform="translate(2 2)"
          fill="none"
          stroke="var(--color-ember)"
          strokeWidth={3}
          strokeDasharray="5 3"
          strokeLinecap="round"
        />
        <path
          d={line}
          fill="none"
          stroke="var(--color-ink)"
          strokeWidth={3}
          strokeDasharray="5 3"
          strokeLinecap="round"
        />
      </g>
      <path d={tip} transform="translate(2 2)" className="draw-in-tip" fill="var(--color-ember)" />
      <path d={tip} className="draw-in-tip" fill="var(--color-ink)" />
    </svg>
  )
}

// On a touch screen in a browser tab: a window telling how to add the site to the home screen,
// where it opens without the browser's bars. Shown once per visit (tab session), so moving
// between routes that mount and unmount Layout never pops it back up after dismissal. Drawn on
// the body so it stands above the bar and the page's isolated layer.
export function InstallHint() {
  const [show, setShow] = useState(
    () => !wasDismissed() && window.matchMedia('(pointer: coarse)').matches && !installed(),
  )
  const [prompt, setPrompt] = useState<InstallPrompt | null>(null)
  const later = useRef<HTMLButtonElement>(null)
  useModalFocus(show, later)

  const dismiss = () => {
    markDismissed()
    setShow(false)
  }

  useEffect(() => {
    const onPrompt = (e: Event) => {
      e.preventDefault()
      setPrompt(e as InstallPrompt)
    }
    const onInstalled = () => {
      markDismissed()
      setShow(false)
    }
    window.addEventListener('beforeinstallprompt', onPrompt)
    window.addEventListener('appinstalled', onInstalled)
    return () => {
      window.removeEventListener('beforeinstallprompt', onPrompt)
      window.removeEventListener('appinstalled', onInstalled)
    }
  }, [])

  useEffect(() => {
    if (!show) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        markDismissed()
        setShow(false)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [show])

  if (!show) return null

  const pointing = !prompt && !menuBelow()
  const glyph = 'mx-1 inline size-[18px] -translate-y-px rounded-[4px] bg-raised p-0.5 text-ink'

  return createPortal(
    // Where an arrow points at the browser's button, the window stands right under that corner,
    // the arrow between them; otherwise it sits in the middle of the screen.
    <div
      className={`fixed inset-0 z-50 flex bg-black/65 px-4 pb-4 [animation:fade-in_0.2s_ease-out] sm:px-8 sm:pb-8 ${
        pointing ? 'items-start justify-end pt-[108px]' : 'items-center justify-center pt-4 sm:pt-8'
      }`}
    >
      {pointing && <Arrow />}
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="install-title"
        className="site-dialog relative max-h-full w-full max-w-[400px] overflow-y-auto border border-line bg-surface p-6 sm:p-7 compact:max-w-[520px] compact:p-5"
      >
        <img
          src="/icon-180.png"
          alt=""
          width={56}
          height={56}
          className="size-14 rounded-[14px] [@media(max-height:500px)]:hidden"
        />
        <h2
          id="install-title"
          className="mt-5 [@media(max-height:500px)]:mt-0 text-[20px] font-bold tracking-[-0.01em] text-ink"
        >
          Add PixelCloud to your home screen
        </h2>
        <p className="mt-2 text-[15px] leading-relaxed text-muted">
          It opens full screen, like an app, without the browser bars.
        </p>
        {!prompt && (
          <p className="mt-4 text-[15px] leading-relaxed text-ink/90">
            {apple() ? (
              <>
                Tap <Share aria-label="Share" className={glyph} /> then “Add to Home Screen”.
              </>
            ) : (
              <>
                Open the browser menu <EllipsisVertical aria-label="menu" className={glyph} /> then “Add to Home
                screen”.
              </>
            )}
          </p>
        )}
        <div className="mt-6 flex gap-3">
          {prompt && (
            <Button className="flex-1" onClick={() => void prompt.prompt().finally(() => setPrompt(null))}>
              Install
            </Button>
          )}
          <Button
            ref={later}
            data-pad-close
            variant="outline"
            className={`${prompt ? '' : 'flex-1'}`}
            onClick={dismiss}
          >
            Not now
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  )
}
