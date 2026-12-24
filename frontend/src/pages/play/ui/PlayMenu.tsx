import { ChevronRight, Power } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { streamFacts } from '@/features/play'
import { absoluteUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { PadHint } from '@/shared/pad/PadHint'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { Swap } from '@/shared/ui/Swap'
import { formatClock, formatCountdown } from '../model/clock'
import { MENU_PAGES, MENU_TITLES, type MenuPage } from '../model/menuPages'
import { Elapsed } from './Elapsed'
import { MenuSubPage, type MenuFacts } from './MenuPages'
import { MenuTiles, type MenuControls } from './MenuTiles'

export interface PlayMenuProps {
  game?: Game
  leaving: boolean
  controls: MenuControls
  facts: MenuFacts
  played: () => number
  // Ending the game keeps its progress: not without the player's saves.
  saves: boolean
  // A demo counts what is left of it, and leaving ends it.
  demoLeftMs: number | null
  onResume: () => void
  onLeave: () => void
  onEnd?: () => void
}

// PlayMenu is what the player can do without leaving the game, which goes on beside it: back to the
// game, the switches of the stream, and the two ways out. Its pages open inside the same frame.
export function PlayMenu(p: PlayMenuProps) {
  const { onResume } = p
  const [page, setPage] = useState<MenuPage | 'main'>('main')
  const [asking, setAsking] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const cameFrom = useRef<MenuPage | 'end' | null>(null)

  const open = (next: MenuPage) => {
    cameFrom.current = next
    box.current?.style.setProperty('--kept', box.current.offsetHeight + 'px')
    setPage(next)
  }
  const toMain = () => {
    box.current?.style.removeProperty('--kept')
    setPage('main')
  }
  const ask = (next: boolean) => {
    cameFrom.current = 'end'
    setAsking(next)
  }

  // The focus goes with what the menu shows: to its first control, and back to the row it came from.
  useLayoutEffect(() => {
    const at = (selector: string) =>
      [...(box.current?.querySelectorAll<HTMLElement>(selector) ?? [])].find((el) => !el.closest('[inert]'))
    const target =
      page !== 'main'
        ? at('[data-menu-first]')
        : asking
          ? at('[data-menu-keep]')
          : cameFrom.current
            ? at(`[data-menu-row="${cameFrom.current}"]`)
            : at('[data-menu-first]')
    target?.focus({ preventScroll: true })
  }, [page, asking])

  // Escape, and the gamepad's B, go one step back: from the question, from a page, from the menu.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || p.leaving) return
      e.preventDefault()
      e.stopPropagation()
      if (asking) setAsking(false)
      else if (page !== 'main') {
        box.current?.style.removeProperty('--kept')
        setPage('main')
      } else onResume()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [asking, page, onResume, p.leaving])

  const facts = streamFacts(p.facts.status.sample, p.facts.status.shown)
  const spec = facts ? [facts.path, facts.picture, facts.fps].filter(Boolean).join(' · ') : 'Playing'
  return (
    <>
      <div className="menu-shade" data-leaving={p.leaving || undefined} onClick={onResume} aria-hidden />
      <div
        ref={box}
        role="dialog"
        aria-modal={!p.leaving}
        aria-label="Session menu"
        className="play-menu swaps"
        data-leaving={p.leaving || undefined}
        inert={p.leaving}
      >
        <Swap id={page} className={`swap menu-page ${page === 'main' ? 'menu-main' : ''}`}>
          {page !== 'main' ? (
            <MenuSubPage page={page} facts={p.facts} onBack={toMain} />
          ) : (
            <>
              <header className="menu-game">
                {p.game?.posterUrl && <img src={absoluteUrl(p.game.posterUrl)} alt="" draggable={false} />}
                <div>
                  <h2>{p.game?.name ?? 'Your game'}</h2>
                  <p className="tabular">{spec}</p>
                </div>
                <b title={p.demoLeftMs === null ? 'Played in this session' : 'Left of the demo'}>
                  {p.demoLeftMs === null ? (
                    <Elapsed read={p.played} format={formatClock} />
                  ) : (
                    <span className="tabular">{formatCountdown(p.demoLeftMs)}</span>
                  )}
                </b>
              </header>
              <button type="button" className="stage-play" data-menu-first onClick={onResume}>
                <span>
                  Resume <PadHint label="B" />
                </span>
                <PixelArrow compact />
              </button>
              <MenuTiles controls={p.controls} />
              <nav className="menu-rows" aria-label="More of the session">
                {MENU_PAGES.map((row) => (
                  <button key={row} type="button" data-menu-row={row} onClick={() => open(row)}>
                    <span>{MENU_TITLES[row]}</span>
                    <ChevronRight aria-hidden />
                  </button>
                ))}
              </nav>
              <footer className="menu-foot swaps">
                <Swap id={asking ? 'ask' : 'ways'}>
                  {asking ? (
                    <>
                      <p>
                        {p.saves
                          ? 'End the game? Its progress is saved first.'
                          : 'End the game? You play without your saves: nothing of it is kept.'}
                      </p>
                      <button type="button" className="stage-btn" data-menu-keep onClick={() => ask(false)}>
                        <span>Keep playing</span>
                      </button>
                      <button type="button" className="stage-btn menu-end" onClick={p.onEnd}>
                        <span>End it</span>
                      </button>
                    </>
                  ) : (
                    <>
                      <p>{p.onEnd ? 'Left as it is, the game waits 5 minutes for you.' : 'Leaving ends the demo.'}</p>
                      <button type="button" className="stage-btn" onClick={p.onLeave}>
                        <span>Leave</span>
                      </button>
                      {p.onEnd && (
                        <button
                          type="button"
                          className="stage-btn menu-end"
                          data-menu-row="end"
                          onClick={() => ask(true)}
                        >
                          <Power aria-hidden />
                          <span>End session</span>
                        </button>
                      )}
                    </>
                  )}
                </Swap>
              </footer>
            </>
          )}
        </Swap>
      </div>
    </>
  )
}
