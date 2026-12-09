import { useEffect, useRef } from 'react'
import { PadHint } from '../nav/PadHint'
import { useLocation } from 'react-router'
import { SHOW_FAQ } from '../config'
import { AboutContent } from './info/AboutContent'
import { FaqContent } from './info/FaqContent'
import { LegalContent } from './info/LegalContent'
import { PixelField } from '../components/PixelField'

// The site's information pages in one: the tab is in the hash, so each tab has its own
// address (/details#legal, /info redirects) and the old page routes (/faq, /about, /legal) redirect here.
const TABS = [
  ...(SHOW_FAQ ? [{ id: 'faq', label: 'FAQ', title: 'Questions and answers' }] : []),
  { id: 'about', label: 'About', title: 'About PixelCloud' },
  { id: 'legal', label: 'Legal', title: 'Legal' },
]

export function InfoPage() {
  const { hash } = useLocation()
  const tab = TABS.some((t) => t.id === hash.slice(1)) ? hash.slice(1) : 'about'
  const scroll = useRef<HTMLDivElement>(null)

  // A new tab starts at the top of the page.
  useEffect(() => {
    scroll.current?.scrollTo({ top: 0 })
  }, [tab])

  const current = TABS.find((t) => t.id === tab)!

  return (
    // The layout keeps the page to the screen and the sections stay put: only the text scrolls.
    // From lg the sections are a list beside the text; below lg they are one switch above it.
    <div className="flex h-full flex-col pt-6 sm:pt-10 lg:grid lg:grid-cols-[200px_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)] lg:gap-16">
      <PixelField at="50% 30%" />
      <nav aria-label="Details sections" className="rise relative shrink-0 lg:self-start">
        <div data-pad-tabs className="flex gap-1 rounded-[12px] bg-surface p-1 lg:flex-col lg:bg-transparent lg:p-0">
          {TABS.map((t) => {
            const on = tab === t.id
            return (
              <a
                key={t.id}
                href={`#${t.id}`}
                aria-current={on ? 'true' : undefined}
                data-pad-item
                className={`flex h-10 flex-1 items-center justify-center rounded-[9px] text-[14px] font-semibold transition-[background-color,color,transform] duration-200 ease-out-expo active:scale-[0.98] lg:h-11 lg:flex-none lg:justify-start lg:px-4 ${
                  on
                    ? 'bg-ink text-ground lg:bg-surface lg:text-ink'
                    : 'text-ink/70 hover:text-ink lg:hover:bg-surface/60'
                }`}
              >
                {/* The ember bar marks the tab for the mouse and grows in; with the gamepad the focus ring does. */}
                <span
                  aria-hidden
                  className={`hidden h-4 origin-center rounded-full bg-ember transition-[width,margin] duration-300 ease-out-expo lg:block in-data-[input=gamepad]:hidden! ${
                    on ? 'mr-3 w-[3px]' : 'mr-0 w-0'
                  }`}
                />
                {t.label}
              </a>
            )
          })}
        </div>
        <span className="absolute right-0 bottom-full mb-2 flex gap-1 lg:top-full lg:bottom-auto lg:left-4 lg:mt-2 lg:mb-0">
          <PadHint label="LT" />
          <PadHint label="RT" />
        </span>
      </nav>
      <div
        ref={scroll}
        data-pad-scroll
        className="mt-6 min-h-0 flex-1 overflow-x-hidden overflow-y-auto pb-16 lg:mt-0 lg:h-full"
      >
        <div key={tab} className="rise">
          <h1 className="text-h1 font-bold tracking-[-0.025em]">{current.title}</h1>
          <div className="mt-8 sm:mt-10">
            {tab === 'faq' && <FaqContent />}
            {tab === 'about' && <AboutContent />}
            {tab === 'legal' && <LegalContent />}
          </div>
        </div>
      </div>
    </div>
  )
}
