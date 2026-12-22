import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type AnimationEvent,
  type CSSProperties,
} from 'react'
import { PadHint } from '@/shared/pad/PadHint'
import { useLocation } from 'react-router'
import { SHOW_FAQ } from '@/shared/config'
import { AboutContent } from './AboutContent'
import { FaqContent } from './FaqContent'
import { LegalContent } from './LegalContent'
import { PixelField } from '@/shared/ui/PixelField'
import { ringStep, useSegmentMarker } from '@/shared/ui/segmentMarker'

// The site's information pages in one: the tab is in the hash, so each tab has its own
// address (/details#legal, /info redirects) and the old page routes (/faq, /about, /legal) redirect here.
const TABS = [
  ...(SHOW_FAQ ? [{ id: 'faq', label: 'FAQ', title: 'Questions and answers' }] : []),
  { id: 'about', label: 'About', title: 'About PixelCloud' },
  { id: 'legal', label: 'Legal', title: 'Legal' },
]

// The ultra variant of the styles (app/styles/utilities.css): an ultrawide screen has room for every tab side by side.
const ULTRA = '(min-width: 1920px) and (min-aspect-ratio: 2/1)'

function useUltra() {
  return useSyncExternalStore(
    (changed) => {
      const query = window.matchMedia(ULTRA)
      query.addEventListener('change', changed)
      return () => query.removeEventListener('change', changed)
    },
    () => window.matchMedia(ULTRA).matches,
  )
}

function Content({ tab, single = false }: { tab: string; single?: boolean }) {
  return (
    <>
      {tab === 'faq' && <FaqContent single={single} />}
      {tab === 'about' && <AboutContent />}
      {tab === 'legal' && <LegalContent />}
    </>
  )
}

export function InfoPage() {
  return useUltra() ? <Columns /> : <Tabs />
}

// Columns lays every tab out at once, side by side: the titles stand still on one line, and each
// column's text scrolls under its own. A column takes the gamepad's focus as a whole, so the d-pad
// goes from column to column and the right stick scrolls the one in focus. The answers of the
// questions stand in one column, like the other texts.
function Columns() {
  return (
    <div className="grid h-full gap-20 pt-10" style={{ gridTemplateColumns: `repeat(${TABS.length}, minmax(0, 1fr))` }}>
      <PixelField at="50% 30%" fixed={false} />
      <h1 className="sr-only">Details</h1>
      {TABS.map((t) => (
        <section key={t.id} id={t.id} className="flex min-h-0 min-w-0 flex-col">
          <h2 className="shrink-0 text-h1 font-bold tracking-[-0.025em]">{t.title}</h2>
          <div
            tabIndex={0}
            // The gamepad's focus lands on About, as the tabs open on it.
            data-pad-landing={t.id === 'about' || undefined}
            data-pad-scroll
            aria-label={t.title}
            className="-mx-4 mt-6 mb-6 min-h-0 flex-1 overflow-y-auto scroll-fade rounded-[12px] px-4 pt-2 pb-16"
          >
            <Content tab={t.id} single />
          </div>
        </section>
      ))}
    </div>
  )
}

// A segment of the switch: the same box on the track and on the marker, so the labels lie level.
const TAB =
  'flex h-10 min-w-0 items-center justify-center rounded-[9px] text-[14px] font-semibold tracking-[0.04em] uppercase lg:h-11 lg:justify-start lg:px-4'

// In the list (from lg) the picked tab's name moves aside for the ember bar, and the bar grows out of
// a point, in the time and the curve of the marker's travel (segmentMarker.ts). With the gamepad the
// focus ring marks the tab: no bar, the name stays.
const MOVE = 'transition-transform duration-(--dur-move) ease-move motion-reduce:transition-none'
const aside = (picked: boolean) =>
  `${MOVE} ${picked ? 'lg:translate-x-[15px] in-data-[input=gamepad]:translate-x-0!' : ''}`

// A tab change slides the text sideways like a strip of pages: the old text leaves on one side
// while the new one comes in from the other, a gap apart, so for a moment both are seen.
type Leaving = { tab: string; forward: boolean; n: number }

function Tabs() {
  const { hash } = useLocation()
  const tab = TABS.some((t) => t.id === hash.slice(1)) ? hash.slice(1) : 'about'
  const scroll = useRef<HTMLDivElement>(null)
  // Where the text stood when the tab changed: the leaving copy keeps that place. It is set on
  // the copy before the first paint, while the scroll box still stands where it was.
  const top = useRef(0)
  const copy = useRef<HTMLDivElement>(null)

  // A new tab starts at the top of the page.
  useEffect(() => {
    scroll.current?.scrollTo({ top: 0 })
  }, [tab])

  const current = TABS.find((t) => t.id === tab)!
  // The first paint does not slide.
  const [shown, setShown] = useState(tab)
  const [leaving, setLeaving] = useState<Leaving | null>(null)
  const at = TABS.findIndex((t) => t.id === tab)
  if (tab !== shown) {
    // The text moves the way the marker does (ringStep): RT from the last tab to the first goes on
    // forward, from the right; a tap on the first tab goes back, from the left.
    const { forward } = ringStep(
      TABS.findIndex((t) => t.id === shown),
      at,
      TABS.length,
    )
    setShown(tab)
    setLeaving({ tab: shown, forward, n: (leaving?.n ?? 0) + 1 })
  }
  const marker = useSegmentMarker(at, TABS.length)
  const n = leaving?.n
  useLayoutEffect(() => {
    if (n && copy.current) copy.current.style.transform = `translateY(${-top.current}px)`
  }, [n])
  const left = (e: AnimationEvent) => {
    if (e.target === e.currentTarget) setLeaving(null)
  }

  return (
    // The layout keeps the page to the screen and the sections stay put: only the text scrolls.
    // From lg the sections are a list beside the text; below lg they are one switch above it.
    <div className="flex h-full flex-col pt-6 sm:pt-10 lg:grid lg:grid-cols-[200px_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)] lg:gap-16">
      <PixelField at="50% 30%" fixed={false} />
      <nav aria-label="Details sections" className="relative shrink-0 lg:self-start">
        {/* One switch: a row of equal segments below lg, a list from lg. The picked one is marked by
            a light layer that flows to it (useSegmentMarker): white with dark labels in the row,
            the surface with the ember bar in the list. With the gamepad the focus ring marks it
            instead of the bar. */}
        <div
          data-pad-tabs
          className="relative grid grid-cols-[repeat(var(--tabs),minmax(0,1fr))] rounded-[12px] bg-surface p-1 lg:grid-cols-1 lg:bg-transparent lg:p-0"
          style={{ '--tabs': TABS.length } as CSSProperties}
        >
          {TABS.map((t) => (
            <a
              key={t.id}
              href={`#${t.id}`}
              aria-current={tab === t.id ? 'true' : undefined}
              // The gamepad's focus lands on the tab the page shows.
              data-pad-landing={tab === t.id || undefined}
              data-pad-item
              data-ring-flush
              className={`${TAB} text-ink/70 transition-[background-color,color,transform] duration-(--dur-2) ease-out-expo hover:text-ink press lg:hover:bg-surface/60`}
            >
              <span className={aside(tab === t.id)}>{t.label}</span>
            </a>
          ))}
          <span
            aria-hidden
            className="pointer-events-none absolute inset-1 grid grid-cols-[repeat(var(--tabs),minmax(0,1fr))] bg-ink [clip-path:inset(0_var(--seg-r)_0_var(--seg-l)_round_9px)] motion-reduce:transition-none! lg:inset-0 lg:grid-cols-1 lg:bg-surface lg:[clip-path:inset(var(--seg-t)_0_var(--seg-b)_0_round_9px)]"
            style={marker}
          >
            {TABS.map((t) => (
              <span key={t.id} className={`${TAB} relative text-ground lg:text-ink`}>
                <span
                  aria-hidden
                  className={`absolute top-1/2 left-4 hidden h-4 w-[3px] -translate-y-1/2 rounded-full bg-ember lg:block in-data-[input=gamepad]:hidden! ${MOVE} ${
                    tab === t.id ? 'scale-100 delay-[90ms]' : 'scale-0'
                  }`}
                />
                <span className={aside(tab === t.id)}>{t.label}</span>
              </span>
            ))}
          </span>
        </div>
        {/* Under the switch, where they do not cover the page's title. */}
        <span className="absolute top-full right-0 mt-2 flex gap-1 lg:right-auto lg:left-4">
          <PadHint label="LT" />
          <PadHint label="RT" />
        </span>
      </nav>
      <div className="relative mt-9 min-h-0 flex-1 overflow-hidden lg:mt-0 lg:h-full">
        {leaving && (
          <div key={leaving.n} aria-hidden inert className="pointer-events-none absolute inset-0 overflow-hidden">
            <div className={leaving.forward ? 'pane-out-left' : 'pane-out-right'} onAnimationEnd={left}>
              <div ref={copy}>
                <h1 className="text-h1 font-bold tracking-[-0.025em]">
                  {TABS.find((t) => t.id === leaving.tab)?.title}
                </h1>
                <div className="mt-8 sm:mt-10">
                  <Content tab={leaving.tab} />
                </div>
              </div>
            </div>
          </div>
        )}
        <div
          ref={scroll}
          data-pad-scroll
          onScroll={(e) => (top.current = e.currentTarget.scrollTop)}
          className="h-full overflow-x-hidden overflow-y-auto pb-16"
        >
          <div key={tab} className={leaving ? (leaving.forward ? 'pane-in-right' : 'pane-in-left') : ''}>
            <h1 className="text-h1 font-bold tracking-[-0.025em]">{current.title}</h1>
            <div className="mt-8 sm:mt-10">
              <Content tab={tab} />
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
