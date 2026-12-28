import { ChevronLeft } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { GameMark, playDuration } from '@/entities/game'
import { keysActions } from '@/entities/keys'
import { PLAY_ASK, type usePlaySession } from '@/features/play'
import { OpenSaves } from '@/features/saves'
import type { Game } from '@/shared/api/types'
import { RECONNECT_WINDOW_MS } from '@/shared/config'
import { usePad } from '@/shared/pad/bindings'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'
import { enter } from '@/shared/pad/page'
import { Swap } from '@/shared/ui/Swap'
import { formatClock, formatCountdown } from '../model/clock'
import { stepsOf, type SessionView } from '../model/sessionView'
import { Elapsed } from './Elapsed'
import { LaunchSteps } from './LaunchSteps'

export interface SessionStageProps extends Pick<
  ReturnType<typeof usePlaySession>,
  'state' | 'busy' | 'untrusted' | 'older'
> {
  view: SessionView
  gameId: string
  game?: Game
  account: string
  demo: boolean
  saves: boolean
  // How long the game was on the screen.
  played: () => number
  // The gamepad's line has room only beside the clock of a large screen.
  roomy: boolean
  onLeave: () => void
  onRestart: () => void
  onTap: () => void
  onDecline: () => void
  onEnd: () => void
  onKeep: () => void
}

const Go = ({ children, onClick }: { children: ReactNode; onClick: () => void }) => (
  <button type="button" className="stage-play" onClick={onClick}>
    {children}
  </button>
)

const Other = ({ children, onClick }: { children: ReactNode; onClick: () => void }) => (
  <button type="button" className="stage-btn" data-pad-landing onClick={onClick}>
    <span>{children}</span>
  </button>
)

// The five minutes the server keeps a game whose player is away.
function WaitsForYou() {
  const [since] = useState(() => Date.now())
  const [left] = useState(() => () => RECONNECT_WINDOW_MS - (Date.now() - since))
  return (
    <div className="play-wait">
      <p>
        <b>
          <Elapsed read={left} format={formatCountdown} />
        </b>{' '}
        left to come back
      </p>
      <span aria-hidden>
        <i style={{ animationDuration: RECONNECT_WINDOW_MS + 'ms' }} />
      </span>
    </div>
  )
}

function Waited() {
  const [since] = useState(() => Date.now())
  const [passed] = useState(() => () => Date.now() - since)
  return (
    <p>
      Waited <Elapsed read={passed} format={formatClock} />
    </p>
  )
}

// SessionStage is every screen around the game, its start, its questions and its end, on one stage: the
// label, the game's logo, what happens, and under it the steps or what can be done.
export function SessionStage(p: SessionStageProps) {
  const { view, demo } = p
  const { kind } = view
  const navigate = useNavigate()
  // An ended session starts on Library: a pad's A then leaves rather than starting the game anew.
  const library = useRef<HTMLAnchorElement>(null)
  // A question takes the pad to its answers, away from Leave.
  const acts = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (kind === 'ended') library.current?.focus({ preventScroll: true })
    else enter(acts.current)
  }, [kind])
  const leave = useRef<HTMLButtonElement>(null)
  usePad(leave, { b: p.onLeave }, { hints: { b: 'Leave' } })

  const toLibrary = (
    <Link ref={library} to={demo ? '/demo' : '/library'} className="stage-btn">
      <span>{demo ? 'Demo' : 'Library'}</span>
    </Link>
  )
  const answer = (question: { answer: (yes: boolean) => void } | null, yes: string) => (
    <div className="play-choice">
      <Go onClick={() => question?.answer(true)}>{yes}</Go>
      <Other
        onClick={() => {
          p.onDecline()
          question?.answer(false)
        }}
      >
        Don’t play
      </Other>
    </div>
  )
  const act = () => {
    switch (kind) {
      case 'steps':
        return <LaunchSteps steps={stepsOf(p.saves)} now={view.step} />
      case 'locked':
        return (
          <div className="play-card glass" data-pad-scroll>
            <OpenSaves account={p.account} titled={false} onWithoutSaves={keysActions.playWithoutSaves} />
          </div>
        )
      case 'closed':
        return (
          <div className="play-choice">
            <Link to="/account" className="stage-play">
              Account
            </Link>
            {toLibrary}
          </div>
        )
      // One session per player: the other game is ended only when the player says so.
      case 'busy':
        return (
          <div className="play-choice">
            <Go onClick={() => p.busy?.answer(true)}>End it and play</Go>
            <Other
              onClick={() => {
                p.busy?.answer(false)
                navigate(`/session/${p.busy?.current.gameId}`, { state: PLAY_ASK })
              }}
            >
              {p.busy?.current.name ? `Back to ${p.busy.current.name}` : 'Back to it'}
            </Other>
          </div>
        )
      case 'untrusted':
        return answer(p.untrusted, 'Play')
      case 'older':
        return answer(p.older, 'Play with it')
      case 'tap':
        return (
          <div className="play-choice">
            <Go onClick={p.onTap}>Tap to play</Go>
          </div>
        )
      case 'lost':
        return <WaitsForYou />
      case 'ending':
        return <span className="play-run" aria-hidden />
      case 'stuck':
        return (
          <div className="play-choice">
            <Go onClick={p.onEnd}>Try again</Go>
            <Other onClick={p.onKeep}>Back to the game</Other>
          </div>
        )
      case 'ended':
        return (
          <div className="play-choice">
            {!demo && p.state.phase === 'ended' && p.state.reason === 'login' ? (
              <Link to={`/login?next=/session/${p.gameId}`} className="stage-play">
                Log in
              </Link>
            ) : (
              !(p.state.phase === 'ended' && p.state.reason === 'blocked') && <Go onClick={p.onRestart}>Start again</Go>
            )}
            {toLibrary}
          </div>
        )
    }
  }

  const minutes = kind === 'ended' ? Math.floor(p.played() / 60_000) : 0
  const attempt = p.state.phase === 'reconnecting' ? p.state.attempt : 0
  return (
    <section className="play-stage" data-kind={kind}>
      <div className="play-words">
        <p className="play-label swaps">
          <Swap as="span" id={view.label}>
            <i aria-hidden />
            {view.label}
          </Swap>
        </p>
        {/* The place is the logo's before the game is known: nothing under it moves then. */}
        {p.game ? <GameMark game={p.game} /> : <div className="game-mark" />}
        <div className="play-told swaps" role="status" aria-live="polite">
          <Swap id={kind + view.title + view.text}>
            <h2>{view.title}</h2>
            <p>{view.text}</p>
          </Swap>
        </div>
        <div ref={acts} className="play-act swaps">
          <Swap id={kind}>{act()}</Swap>
        </div>
      </div>
      <footer className="play-foot">
        <div className="play-time swaps">
          <Swap id={kind === 'lost' ? 'attempt' + attempt : kind === 'ended' ? 'played' : 'waited'}>
            {kind === 'lost' ? (
              attempt > 1 && <p className="tabular">Attempt {attempt}</p>
            ) : kind === 'ended' ? (
              minutes > 0 && <p className="tabular">Played {playDuration(minutes * 60_000, true)}</p>
            ) : (
              <Waited />
            )}
          </Swap>
        </div>
        {p.roomy && kind !== 'ended' && (
          <div className="play-pad">
            <GamepadStatus line />
          </div>
        )}
        {kind !== 'ended' && kind !== 'closed' && (
          <button ref={leave} data-pad-skip type="button" className="play-leave" onClick={p.onLeave}>
            <ChevronLeft aria-hidden />
            Leave
          </button>
        )}
      </footer>
    </section>
  )
}
