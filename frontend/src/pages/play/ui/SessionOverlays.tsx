import type { Ref } from 'react'
import { useNavigate } from 'react-router'
import { PLAY_ASK, type EndReason, type usePlaySession } from '@/features/play'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'
import { Button, ButtonLink } from '@/shared/ui'
import { Overlay, Spinning } from './Overlay'

type Session = ReturnType<typeof usePlaySession>

const ENDED: Record<EndReason, { title: string; text: string }> = {
  restart: {
    title: 'The session has ended',
    text: 'The game was closed, the server dropped it, or you were away longer than 5 minutes.',
  },
  login: { title: 'Your login has expired', text: 'Log in again to come back to the game.' },
  blocked: { title: 'This account is blocked', text: 'Ask the owner of PixelCloud.' },
  error: { title: 'Something went wrong', text: '' },
}

// StartOverlay covers the stream until the game runs: the station starts it once it has the keys
// of the player's saved games, and some starts ask the player first.
export function StartOverlay({
  untrusted,
  older,
  saving,
  start,
  demo,
}: Pick<Session, 'untrusted' | 'older' | 'saving' | 'start'> & { demo: boolean }) {
  return (
    <Overlay>
      {untrusted ? (
        <>
          <h1 className="text-[24px] font-bold tracking-[-0.01em]">Steam does not remember you on this server</h1>
          <p className="mt-3 text-[15px] leading-relaxed text-muted">
            The owner has not marked this server as trusted. Steam asks you to sign in with its QR code in the game, and
            signs out of your account when the session ends: your sign-in does not stay here.
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Button onClick={() => untrusted.answer(true)}>Play</Button>
            <Button variant="ghost" onClick={() => untrusted.answer(false)}>
              Don’t play
            </Button>
          </div>
        </>
      ) : older ? (
        <>
          <h1 className="text-[24px] font-bold tracking-[-0.01em]">These saved games are older than your last ones</h1>
          <p className="mt-3 text-[15px] leading-relaxed text-muted">
            {older.copy.offered === 0
              ? 'The server offers saved games from before they were locked with your password.'
              : 'The server offers an older copy than your last game on this device made.'}{' '}
            Your last game may not have been saved, or the owner restored an older copy. If you play with it, newer
            progress does not come back.
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Button onClick={() => older.answer(true)}>Play with it</Button>
            <Button variant="ghost" onClick={() => older.answer(false)}>
              Don’t play
            </Button>
          </div>
        </>
      ) : (
        <>
          <Spinning />
          {/* The keys wait for the copy of the game that just ended to reach the hub. */}
          <h1 className="mt-7 text-[24px] font-bold tracking-[-0.01em]">
            {saving
              ? 'Saving your last game'
              : demo || start === 'starting'
                ? 'Starting the game'
                : 'Opening your saved games'}
          </h1>
          <p className="mt-3 text-[15px] text-muted">
            {saving ? 'It has just ended; its saves reach the server in a moment.' : 'This takes a few seconds.'}
          </p>
        </>
      )}
    </Overlay>
  )
}

export function TapToPlayOverlay({ onTap }: { onTap: () => void }) {
  return (
    <Overlay>
      <h1 className="text-[24px] font-bold tracking-[-0.01em]">The game is ready</h1>
      <p className="mt-3 text-[15px] text-muted">This browser starts the picture and sound after a tap.</p>
      <div className="mt-8 flex justify-center">
        <Button onClick={onTap}>Tap to play</Button>
      </div>
    </Overlay>
  )
}

// PhaseOverlay is everything before and after the stream: another game still running, the
// connection's steps, and the end of the session.
export function PhaseOverlay({
  state,
  busy,
  saving,
  gameId,
  demo,
  library,
  onRestart,
}: Pick<Session, 'state' | 'busy' | 'saving'> & {
  gameId: string
  demo: boolean
  library: Ref<HTMLAnchorElement>
  onRestart: () => void
}) {
  const navigate = useNavigate()
  return (
    <Overlay note={state.phase === 'ended' ? undefined : <GamepadStatus centered />}>
      {busy ? (
        // One session per player: the other game is ended only when the player says so.
        <>
          <h1 className="text-[24px] font-bold tracking-[-0.01em]">
            {busy.current.name ? `You are still playing ${busy.current.name}` : 'You are still in another game'}
          </h1>
          <p className="mt-3 text-[15px] leading-relaxed text-muted">
            One game runs at a time. End it to start this one: its progress is saved first. A game left without ending
            waits 5 minutes for you.
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Button onClick={() => busy.answer(true)}>End it and play</Button>
            <Button
              variant="ghost"
              onClick={() => {
                busy.answer(false)
                navigate(`/session/${busy.current.gameId}`, { state: PLAY_ASK })
              }}
            >
              {busy.current.name ? `Back to ${busy.current.name}` : 'Back to it'}
            </Button>
          </div>
        </>
      ) : state.phase === 'ended' ? (
        <>
          <h1 className="text-[28px] font-bold tracking-[-0.02em]">{state.title || ENDED[state.reason].title}</h1>
          <p className="mt-3 text-[15px] leading-relaxed text-muted">
            {state.reason === 'error'
              ? state.message
              : demo && state.reason === 'restart'
                ? 'The 5-minute demo session ended or the game was closed.'
                : ENDED[state.reason].text}
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            {!demo && state.reason === 'login' ? (
              <ButtonLink to={`/login?next=/session/${gameId}`}>Log in</ButtonLink>
            ) : state.reason !== 'blocked' ? (
              <Button onClick={onRestart}>Start again</Button>
            ) : null}
            <ButtonLink ref={library} to={demo ? '/demo' : '/library'} variant="ghost">
              {demo ? 'Demo' : 'Library'}
            </ButtonLink>
          </div>
        </>
      ) : (
        <>
          <Spinning />
          <h1 className="mt-7 text-[24px] font-bold tracking-[-0.01em]">
            {state.phase === 'binding' && saving
              ? 'Saving your last game'
              : state.phase === 'binding'
                ? 'Starting the game on the server'
                : state.phase === 'connecting'
                  ? 'Connecting to the stream'
                  : 'Connection lost. Reconnecting'}
          </h1>
          <p className="mt-3 text-[15px] text-muted">
            {state.phase === 'reconnecting'
              ? `Attempt ${state.attempt}. The game is paused and waits for you for 5 minutes.`
              : state.phase === 'binding' && saving
                ? 'It has just ended; its saves reach the server in a moment.'
                : 'This takes a few seconds.'}
          </p>
        </>
      )}
    </Overlay>
  )
}
