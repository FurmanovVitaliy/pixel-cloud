import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type AnimationEvent,
  type CSSProperties,
} from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { SHOW_FAQ } from '@/shared/config'
import { usePad } from '@/shared/pad/bindings'
import { enter } from '@/shared/pad/page'
import { PadHint } from '@/shared/pad/PadHint'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import { goRound, ringStep, useSegmentMarker } from '@/shared/ui/segmentMarker'
import { AuthTitle } from '@/widgets/auth-scene'
import { AboutContent } from './AboutContent'
import type { Asked } from './AskList'
import { FaqContent } from './FaqContent'
import { InfoWires } from './InfoWires'
import { LegalContent } from './LegalContent'
import '@/shared/ui/panel.css'
import './info.css'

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

// What is open on each tab, by the tab's id, and how to change it.
type Open = [Record<string, string>, (tab: string, name: string) => void]

function Content({ tab, open: [open, onOpen] }: { tab: string; open: Open }) {
  const asked: Asked = [open[tab], (name) => onOpen(tab, name)]
  return (
    <div className="info-body">
      {tab === 'faq' && <FaqContent asked={asked} />}
      {tab === 'about' && <AboutContent />}
      {tab === 'legal' && <LegalContent asked={asked} />}
    </div>
  )
}

// A title that stands still: the words and the amber pixel, with no pixels settling into it.
const words = (title: string) => (
  <span>
    {title}
    <i aria-hidden />
  </span>
)

export function InfoPage() {
  const ultra = useUltra()
  const [open, setOpen] = useState<Record<string, string>>({})
  const asks: Open = [open, (tab, name) => setOpen((all) => ({ ...all, [tab]: name }))]
  return (
    <>
      <div aria-hidden className="account-light absolute inset-0 -z-10">
        <ReticleGrid mask="form" className="-z-1" />
      </div>
      {ultra ? <Columns open={asks} /> : <Tabs open={asks} />}
    </>
  )
}

const COUNT = { '--tabs': TABS.length } as CSSProperties

// Columns lays every tab out at once, side by side: the titles stand still on one line, and each
// column's text scrolls under its own. A column takes the gamepad's focus as a whole, so the d-pad
// goes from column to column and the right stick scrolls the one in focus.
function Columns({ open }: { open: Open }) {
  return (
    <div className="info info-columns" style={COUNT}>
      <h1 className="sr-only">About</h1>
      {TABS.map((t) => (
        <section key={t.id} id={t.id}>
          <header className="info-title">
            <h2>{words(t.title)}</h2>
          </header>
          <div
            tabIndex={0}
            // The gamepad's focus lands on About, as the tabs open on it.
            data-pad-landing={t.id === 'about' || undefined}
            data-pad-scroll
            aria-label={t.title}
            className="info-scroll"
          >
            <Content tab={t.id} open={open} />
          </div>
        </section>
      ))}
    </div>
  )
}

// A tab change slides the text sideways like a strip of pages: the old text leaves on one side
// while the new one comes in from the other, a gap apart, so for a moment both are seen.
type Leaving = { tab: string; forward: boolean; n: number }

function Tabs({ open }: { open: Open }) {
  const { hash, search } = useLocation()
  const navigate = useNavigate()
  const tab = TABS.some((t) => t.id === hash.slice(1)) ? hash.slice(1) : 'about'
  const scroll = useRef<HTMLDivElement>(null)
  // Where the text stood when the tab changed: the leaving copy keeps that place. It is set on
  // the copy before the first paint, while the scroll box still stands where it was.
  const top = useRef(0)
  const copy = useRef<HTMLDivElement>(null)

  // A new tab starts at the top of the page.
  useEffect(() => {
    scroll.current?.scrollTo({ top: 0 })
    enter(scroll.current)
  }, [tab])

  const current = TABS.find((t) => t.id === tab)!
  // The first paint does not slide.
  const [shown, setShown] = useState(tab)
  // The title settles out of pixels as the page opens. After that the slide is the move.
  const [opened, setOpened] = useState(false)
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
    setOpened(true)
    setLeaving({ tab: shown, forward, n: (leaving?.n ?? 0) + 1 })
  }
  const marker = useSegmentMarker(at, TABS.length)
  // The triggers switch tabs. The pad stays in the content.
  const track = useRef<HTMLDivElement>(null)
  const turn = (by: 1 | -1) => {
    // The address is ahead of the page while a tab is still being drawn: fast presses go on from it.
    const asked = TABS.findIndex((t) => t.id === window.location.hash.slice(1))
    const from = asked < 0 ? at : asked
    const next = (from + by + TABS.length) % TABS.length
    if (Math.abs(next - from) > 1) goRound()
    // Keep the router's history index so B leaves the section in one step.
    void navigate({ search, hash: '#' + TABS[next]!.id }, { replace: true })
  }
  usePad(track, TABS.length > 1 ? { lt: () => turn(-1), rt: () => turn(1) } : null)
  const n = leaving?.n
  useLayoutEffect(() => {
    if (n && copy.current) copy.current.style.transform = `translateY(${-top.current}px)`
  }, [n])
  const left = (e: AnimationEvent) => {
    if (e.target === e.currentTarget) setLeaving(null)
  }

  return (
    // The layout keeps the page to the screen and the sections stay put: only the text scrolls.
    // On a wide screen the sections are a list beside the text, on a narrow one a switch above it.
    <div className="info">
      <nav aria-label="About sections" className="info-tabs">
        {/* The picked tab is marked by a raised layer that flows to it (useSegmentMarker), and in
            the list by the amber pixel as well. */}
        <div ref={track} className="info-track" style={COUNT} data-pad-skip>
          <span aria-hidden className="info-marker">
            <i style={marker} />
          </span>
          {TABS.map((t) => (
            <Link
              key={t.id}
              to={{ search, hash: '#' + t.id }}
              aria-current={tab === t.id ? 'true' : undefined}
              className="info-tab press"
            >
              <span>{t.label}</span>
            </Link>
          ))}
        </div>
        {/* Under the switch, where they do not cover the page's title. */}
        <span className="info-hints">
          <PadHint label="LT" />
          <PadHint label="RT" />
        </span>
      </nav>
      <div className="info-pane">
        {leaving && (
          <div key={leaving.n} aria-hidden inert className="pointer-events-none absolute inset-0 overflow-hidden">
            <div className={leaving.forward ? 'pane-out-left' : 'pane-out-right'} onAnimationEnd={left}>
              <div ref={copy}>
                <header className="info-title">
                  <h1>{words(TABS.find((t) => t.id === leaving.tab)!.title)}</h1>
                </header>
                <Content tab={leaving.tab} open={open} />
              </div>
            </div>
          </div>
        )}
        <div
          ref={scroll}
          aria-label={current.title}
          data-pad-landing
          data-pad-zone
          data-pad-scroll
          onScroll={(e) => (top.current = e.currentTarget.scrollTop)}
          className="info-scroll"
        >
          <div key={tab} className={leaving ? (leaving.forward ? 'pane-in-right' : 'pane-in-left') : ''}>
            <header className={opened ? 'info-title' : 'info-title auth-heading'}>
              {opened ? <h1>{words(current.title)}</h1> : <AuthTitle title={current.title} />}
            </header>
            <Content tab={tab} open={open} />
          </div>
        </div>
      </div>
      <InfoWires tab={tab} />
    </div>
  )
}
