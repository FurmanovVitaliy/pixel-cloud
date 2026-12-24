import { ChevronLeft } from 'lucide-react'
import type { ReactNode } from 'react'
import { streamFacts, type useStreamStatus } from '@/features/play'
import { PadHint } from '@/shared/pad/PadHint'
import { MENU_TITLES, type MenuPage } from '../model/menuPages'

export interface MenuFacts {
  pad: Gamepad | null
  // The gamepad drawn on the screen plays in place of a real one.
  touch: boolean
  keyboard: boolean
  tv: boolean
  statsKey: boolean
  // Whether the server passed the owner's check; undefined while that is not known, or in a demo.
  trusted?: boolean
  status: ReturnType<typeof useStreamStatus>
}

const Row = ({ name, children, on }: { name: string; children: ReactNode; on?: boolean }) => (
  <div>
    <dt>{name}</dt>
    <dd data-on={on || undefined}>{children}</dd>
  </div>
)

function Controllers({ pad, touch, keyboard, tv }: MenuFacts) {
  const real = pad && !touch
  return (
    <>
      <dl className="menu-facts">
        <Row name="Gamepad" on={!!real}>
          {real ? pad.id.replace(/\s*\(.*\)\s*$/, '') : 'None connected'}
        </Row>
        {touch && (
          <Row name="Touch gamepad" on>
            Playing
          </Row>
        )}
        {!tv && (
          <>
            <Row name="Keyboard" on={keyboard}>
              {keyboard ? 'Goes to the game' : 'None found'}
            </Row>
            <Row name="Mouse" on={keyboard}>
              {keyboard ? 'Click the game to use it' : 'None found'}
            </Row>
          </>
        )}
      </dl>
      {!real && <p className="menu-note">Connect a gamepad and press any button on it: the browser sees it then.</p>}
    </>
  )
}

function Stream({ keyboard, tv, statsKey, trusted, status }: MenuFacts) {
  const facts = streamFacts(status.sample, status.shown)
  const keys = keyboard && !tv
  return (
    <>
      <dl className="menu-facts">
        {keys && (
          <>
            <Row name="This menu">
              <kbd>Ctrl M</kbd>
            </Row>
            {statsKey && (
              <Row name="Stream stats">
                <kbd>Ctrl H</kbd>
              </Row>
            )}
            <Row name="Let go of the mouse">
              <kbd>Esc</kbd>
            </Row>
          </>
        )}
        <Row name="This menu, gamepad">
          <kbd>Hold Start</kbd>
        </Row>
        <Row name="Steam’s menu">
          <kbd>Back + Start</kbd>
        </Row>
      </dl>
      <dl className="menu-facts">
        {facts && (
          <>
            <Row name="Picture">{[facts.picture, facts.fps, facts.codec].filter(Boolean).join(' · ')}</Row>
            <Row name="Connection">{[facts.path, facts.rate].filter(Boolean).join(' · ') || '—'}</Row>
            {facts.delay && <Row name="Delay">{facts.delay}</Row>}
          </>
        )}
        {trusted !== undefined && (
          <Row name="Server" on={trusted}>
            {trusted ? 'Verified' : 'Not verified'}
          </Row>
        )}
      </dl>
    </>
  )
}

// A page of the menu, in the same frame: its title is the way back.
export function MenuSubPage({ page, facts, onBack }: { page: MenuPage; facts: MenuFacts; onBack: () => void }) {
  return (
    <>
      <button type="button" className="menu-back" data-menu-first onClick={onBack}>
        <ChevronLeft aria-hidden />
        <span>{MENU_TITLES[page]}</span>
        <PadHint label="B" />
      </button>
      <div className="menu-page-body" data-pad-scroll>
        {page === 'controllers' ? <Controllers {...facts} /> : <Stream {...facts} />}
      </div>
    </>
  )
}
