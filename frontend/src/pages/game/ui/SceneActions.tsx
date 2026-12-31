import { ArrowUpRight, Clapperboard, Pin, X } from 'lucide-react'
import { useRef } from 'react'
import { usePad } from '@/shared/pad/bindings'
import { Link } from 'react-router'
import { canPlay, usePins, type useCurrentPlay, type playState } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { PLAY_ASK } from '@/features/play'
import { STEAM_PRIVACY_URL, useSteamLink } from '@/features/steam-link'
import { steamStoreUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'

type State = ReturnType<typeof playState>

function OutLink({ href, children }: { href: string; children: string }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" data-pad-landing className="stage-btn">
      <span>{children}</span>
      <ArrowUpRight aria-hidden />
    </a>
  )
}

// The one thing to do with the game now: play it, come back to it, or take the step that opens it.
function Main({ game, state, resume }: { game: Game; state: State; resume: boolean }) {
  const link = useSteamLink()
  if (resume || canPlay(state))
    return (
      <Link
        to={'/session/' + game.id}
        state={PLAY_ASK}
        data-pad-landing
        data-pad-action={resume ? 'Resume' : 'Play'}
        className="stage-play"
      >
        {resume ? 'Resume' : 'Play now'}
      </Link>
    )
  if (state === 'unlinked')
    return (
      <button
        type="button"
        data-pad-landing
        className="stage-play"
        disabled={link.isPending}
        onClick={() => link.mutate()}
      >
        Link Steam to play
      </button>
    )
  if (state === 'hidden') return <OutLink href={STEAM_PRIVACY_URL}>Privacy settings</OutLink>
  if (game.steamAppId) return <OutLink href={steamStoreUrl(game.steamAppId)}>Steam store</OutLink>
  return (
    <button type="button" className="stage-btn" disabled>
      Not available
    </button>
  )
}

const WHY: Partial<Record<State, string>> = {
  'not-owned': 'This game is not in your Steam library.',
  unlinked: 'Link your Steam account to play the games you own there.',
  hidden: 'Your games are hidden on Steam. Set “Game details” to Public.',
}

export function SceneActions({
  game,
  state,
  live,
  trailer,
}: {
  game: Game
  state: State
  live: ReturnType<typeof useCurrentPlay>
  // Nothing for a game without one.
  trailer?: { on: boolean; toggle: () => void }
}) {
  const { user } = useMe()
  const pins = usePins(user?.username)
  const pinned = pins.set.has(game.id)
  const actions = useRef<HTMLDivElement>(null)
  usePad(actions, { r3: () => pins.toggle(game.id) }, { hints: { r3: pinned ? 'Unpin' : 'Pin' } })
  const pin = (pinned ? 'Unpin ' : 'Pin ') + game.name
  const watch = trailer?.on ? 'Close the trailer' : 'Watch the trailer'
  const note = live?.label ?? WHY[state]
  return (
    <div ref={actions} className="scene-actions" data-pad-zone>
      <Main game={game} state={state} resume={!!live} />
      {trailer && (
        <button
          type="button"
          className="stage-btn scene-trailer"
          data-pad-action={trailer.on ? 'Close trailer' : 'Trailer'}
          aria-label={watch}
          title={watch}
          onClick={trailer.toggle}
        >
          {trailer.on ? <X aria-hidden /> : <Clapperboard aria-hidden />}
          <span>{trailer.on ? 'Close' : 'Trailer'}</span>
        </button>
      )}
      <button
        type="button"
        data-pad-skip
        className="stage-pin"
        aria-label={pin}
        title={pin}
        aria-pressed={pinned}
        onClick={() => pins.toggle(game.id)}
      >
        <Pin fill={pinned ? 'currentColor' : 'none'} aria-hidden />
      </button>
      {note && (
        <p className="scene-note" data-live={!!live || undefined}>
          {note}
        </p>
      )}
    </div>
  )
}
