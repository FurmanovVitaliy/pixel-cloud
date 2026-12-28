import { ArrowUpRight, ImageOff, Lock, Pin, Star } from 'lucide-react'
import { ViewTransition, useState } from 'react'
import { Link } from 'react-router'
import { ageTag, canPlay, useGameIntent } from '@/entities/game'
import { PLAY_ASK } from '@/features/play'
import { sized, steamStoreUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { coverName } from '@/shared/lib/pageMotion'
import { Swap } from '@/shared/ui/Swap'
import type { Collection } from '../model/useCollection'

type Item = { game: Game; shelf: Collection }

export function Artwork({ game, shelf, shared = false }: Item & { shared?: boolean }) {
  const [broken, setBroken] = useState('')
  const live = shelf.play?.gameId === game.id
  const locked = !canPlay(shelf.states.get(game.id) ?? 'open') && !live
  const art = (
    <span className="lib-art" data-ring-edge data-locked={locked || undefined}>
      {game.posterUrl && broken !== game.posterUrl ? (
        <img
          src={sized(game.posterUrl, shared ? 'cover_big_2x' : 'cover_big')}
          loading="lazy"
          fetchPriority={shelf.current === game ? 'high' : undefined}
          alt=""
          draggable={false}
          onError={() => setBroken(game.posterUrl)}
        />
      ) : (
        <span className="grid h-full place-content-center justify-items-center gap-2 p-2 text-center text-sm font-bold text-muted">
          <ImageOff aria-hidden />
          <span className="line-clamp-2">{game.name}</span>
        </span>
      )}
      {locked && (
        <span className="absolute top-2 left-2 rounded-lg bg-ground/90 p-2">
          <Lock size={15} aria-label="Locked" />
        </span>
      )}
      {live && (
        <span className="absolute top-2 left-2 max-w-[90%] truncate rounded-lg bg-ground/90 px-2 py-1 text-xs font-bold">
          {shelf.play?.label}
        </span>
      )}
    </span>
  )
  return shared ? (
    <ViewTransition name={coverName(game.id)} share="hero" default="none" enter="none" exit="none" update="none">
      {art}
    </ViewTransition>
  ) : (
    art
  )
}

// full names every genre, last, so a narrow line cuts genres and never the year or the store.
export function Facts({ game, short = false, full = false }: { game: Game; short?: boolean; full?: boolean }) {
  const store = game.steamAppId ? 'Steam' : game.platform
  const facts = short
    ? game.genres?.[0]
    : (full
        ? [game.releaseDate, ageTag(game), store, game.genres?.join(', ')]
        : [game.genres?.[0], game.releaseDate, store]
      )
        .filter(Boolean)
        .join(' · ')
  return (
    <div className="lib-facts">
      {game.rating > 0 && (
        <span className="tabular flex shrink-0 items-center gap-1 font-bold text-ink">
          <Star size={14} className="fill-ember text-ember" aria-hidden />
          {(game.rating / 10).toFixed(1)}
          <span className="sr-only"> out of 10</span>
        </span>
      )}
      {facts && (
        <span className="truncate" title={full ? facts : undefined}>
          {facts}
        </span>
      )}
    </div>
  )
}

export function PinGame({ game, shelf }: Item) {
  const on = shelf.pins.has(game.id)
  const title = (on ? 'Unpin ' : 'Pin ') + game.name
  return (
    <button
      type="button"
      className="lib-tool lib-pin"
      data-pad-key="pin"
      data-pad-action={on ? 'Unpin' : 'Pin'}
      // Between the covers of the grid the pin would take a push of its own at every step.
      data-pad-skip
      title={title}
      aria-label={title}
      aria-pressed={on}
      onClick={() => {
        shelf.select(game.id)
        shelf.toggle(game.id)
      }}
    >
      <Pin aria-hidden size={18} fill={on ? 'currentColor' : 'none'} />
    </button>
  )
}

// In Split they close the row of the name, with Play at its right edge.
export function Actions({ game, shelf }: Item) {
  const intent = useGameIntent(game)
  const resume = shelf.play?.gameId === game.id
  const state = shelf.states.get(game.id) ?? 'open'
  const store = state === 'not-owned' && !!game.steamAppId
  const reel = shelf.view === 'Reel'
  return (
    <div className="lib-actions" data-pad-zone={reel || undefined} data-pad-landing={reel || undefined}>
      {!reel && <PinGame game={game} shelf={shelf} />}
      <div className="lib-main swaps" data-pad-landing={!reel || undefined}>
        <Swap id={resume ? 'resume' : canPlay(state) ? 'play' : store ? 'store' : state}>
          {resume || canPlay(state) ? (
            <Link
              to={'/session/' + game.id}
              state={PLAY_ASK}
              data-pad-action={resume ? 'Resume' : 'Play'}
              data-pad-key="play"
              className="auth-submit"
              data-resume={resume || undefined}
            >
              {resume ? 'Resume' : 'Play now'}
            </Link>
          ) : store ? (
            <a
              data-pad-action="Steam store"
              href={steamStoreUrl(game.steamAppId!)}
              className="lib-tool"
              target="_blank"
              rel="noreferrer"
            >
              Steam store <ArrowUpRight aria-hidden size={17} />
            </a>
          ) : (
            <button className="lib-tool" disabled>
              {state === 'hidden' ? 'Hidden' : state === 'unlinked' ? 'Locked' : 'Not owned'}
              <Lock aria-hidden size={15} />
            </button>
          )}
        </Swap>
      </div>
      {reel && (
        <>
          <Link
            className="lib-tool"
            data-pad-key="details"
            data-pad-action="Details"
            state={{ fromCollection: true }}
            to={'/game/' + game.id}
            {...intent}
          >
            Game details
          </Link>
          <PinGame game={game} shelf={shelf} />
        </>
      )}
    </div>
  )
}
