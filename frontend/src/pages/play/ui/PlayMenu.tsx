import { Power } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { streamFacts, type useStreamStatus } from '@/features/play'
import { absoluteUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { enter } from '@/shared/pad/page'
import { Swap } from '@/shared/ui/Swap'
import { formatClock, formatCountdown } from '../model/clock'
import { Elapsed } from './Elapsed'
import { MenuDetails, type MenuFacts } from './MenuDetails'
import { MenuTiles, type MenuControls } from './MenuTiles'

export interface PlayMenuProps {
  game?: Game
  leaving: boolean
  controls: MenuControls
  facts: MenuFacts
  status: ReturnType<typeof useStreamStatus>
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
// game, the switches of the stream, what plays it and how, and the two ways out.
export function PlayMenu(p: PlayMenuProps) {
  const { onResume } = p
  const [asking, setAsking] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const asked = useRef(false)

  const ask = (next: boolean) => {
    asked.current = true
    setAsking(next)
  }

  // The focus goes with what the menu shows: to its first control, to the question, and back from it.
  useLayoutEffect(() => {
    if (!asking && !asked.current && document.documentElement.dataset.input === 'gamepad') {
      enter(box.current)
      return
    }
    const first = asking ? '[data-menu-keep]' : asked.current ? '[data-menu-ask]' : '[data-menu-first]'
    const live = [...(box.current?.querySelectorAll<HTMLElement>(first) ?? [])].find((el) => !el.closest('[inert]'))
    live?.focus({ preventScroll: true })
  }, [asking])

  // Escape, and the gamepad's B, go one step back: from the question, from the menu.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || p.leaving) return
      e.preventDefault()
      e.stopPropagation()
      if (asking) setAsking(false)
      else onResume()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [asking, onResume, p.leaving])

  const facts = streamFacts(p.status.sample, p.status.shown)
  const spec = facts ? [facts.path, facts.picture, facts.fps].filter(Boolean).join(' · ') : 'Playing'
  return (
    <>
      <div className="menu-shade" data-leaving={p.leaving || undefined} onClick={onResume} aria-hidden />
      <div
        ref={box}
        role="dialog"
        aria-modal={!p.leaving}
        aria-label="Session menu"
        data-pad-back={asking ? 'Cancel' : 'Resume'}
        className="play-menu"
        data-leaving={p.leaving || undefined}
        inert={p.leaving}
      >
        <div className="menu-main" data-pad-scroll>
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
          <button data-pad-skip type="button" className="stage-play" data-menu-first onClick={onResume}>
            Resume
          </button>
          <MenuTiles controls={p.controls} />
          <MenuDetails {...p.facts} />
          <footer className="menu-foot swaps" data-pad-scope={asking || undefined}>
            <Swap id={asking ? 'ask' : 'ways'}>
              {asking ? (
                <>
                  <p>
                    {p.saves
                      ? 'End the game? Its progress is saved first.'
                      : 'End the game? You play without your saves: nothing of it is kept.'}
                  </p>
                  <button
                    type="button"
                    data-pad-action="Keep playing"
                    className="stage-btn"
                    data-menu-keep
                    onClick={() => ask(false)}
                  >
                    <span>Keep playing</span>
                  </button>
                  <button type="button" data-pad-action="End session" className="stage-btn menu-end" onClick={p.onEnd}>
                    <span>End it</span>
                  </button>
                </>
              ) : (
                <>
                  <p>{p.onEnd ? 'Left as it is, the game waits 5 minutes for you.' : 'Leaving ends the demo.'}</p>
                  <button type="button" className="stage-btn" data-pad-action="Leave" onClick={p.onLeave}>
                    <span>Leave</span>
                  </button>
                  {p.onEnd && (
                    <button
                      type="button"
                      className="stage-btn menu-end"
                      data-pad-action="Review"
                      data-menu-ask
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
        </div>
      </div>
    </>
  )
}
