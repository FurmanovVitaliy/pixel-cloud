import { ImageOff, Lock, Star } from 'lucide-react'
import { ViewTransition, useState } from 'react'
import { Link } from 'react-router'
import { coverName } from '@/shared/lib/pageMotion'
import { useGameIntent } from '../model/gameIntent'
import { sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { ageTag } from '../model/library'
import type { PlayState } from '../model/steam'

// A tile: the cover is the whole card, the words lie on its foot over a dense shade, in the order
// name, studio, square-cornered outlined tags
// (the age rating and up to two genres, one row: a tag that does not fit drops out), the
// rating last. On hover the cover lifts and brightens; the keyboard or the gamepad puts the
// pixel corners around it, and in the gamepad mode the other covers dim.
// The game the player has a session of carries its state and device in the top corner.
// In the steam mode a game the player's Steam account does not own is dimmed and marked;
// its page still opens, with the way to the Steam store.
export function GameCard({
  game,
  state = 'open',
  play,
  to,
}: {
  game: Game
  state?: PlayState
  // The player's own session of this game, if they have one.
  play?: { connected: boolean; label: string }
  to?: string
}) {
  const [broken, setBroken] = useState(false)
  const intent = useGameIntent(game)
  const locked = state === 'not-owned'
  const age = ageTag(game)
  const tags = [age, ...(game.genres ?? []).slice(0, 2)].filter((t): t is string => !!t)
  return (
    <Link
      to={to ?? `/game/${game.id}`}
      {...(to ? {} : intent)}
      data-ring-flush
      className="group relative block rounded-[14px] focus-visible:outline-offset-4"
    >
      <ViewTransition name={coverName(game.id)} share="hero" default="none" enter="none" exit="none" update="none">
        <div className="tile-cover relative aspect-[3/4] overflow-hidden rounded-[14px] bg-raised shadow-[0_18px_40px_-22px_rgba(0,0,0,0.9)] ring-1 ring-white/8 transition-[translate,box-shadow,opacity] duration-(--dur-4) ease-out-expo group-hover:-translate-y-1 group-hover:shadow-[0_30px_50px_-20px_rgba(0,0,0,0.95)] group-hover:ring-white/20">
          {game.posterUrl && !broken ? (
            <img
              // IGDB's cover at 528 px across: the widest card is 504 device pixels (a phone on its
              // side); its 1080p cover is twice the bytes for the same picture. Steam's stay as they are.
              src={sized(game.posterUrl, 'cover_big_2x')}
              alt=""
              loading="lazy"
              onError={() => setBroken(true)}
              className={`absolute inset-0 size-full object-cover transition-[filter] duration-(--dur-slow) ease-out-expo ${
                locked
                  ? 'opacity-60 grayscale group-hover:grayscale-[0.4] group-focus-visible:grayscale-[0.4] in-data-[input=gamepad]:group-data-pad-focus:grayscale-[0.4]'
                  : 'group-hover:brightness-110'
              }`}
            />
          ) : (
            <div className="absolute inset-0 grid place-items-center pb-[35%] text-faint">
              <ImageOff className="size-8" aria-hidden />
            </div>
          )}

          {/* The shade under the words: nearly opaque at the foot, so they read over any art. */}
          <div
            aria-hidden
            className="absolute inset-x-0 bottom-0 h-[68%] bg-[linear-gradient(0deg,color-mix(in_srgb,var(--color-ground)_98%,transparent)_0%,color-mix(in_srgb,var(--color-ground)_92%,transparent)_32%,color-mix(in_srgb,var(--color-ground)_60%,transparent)_62%,transparent_100%)]"
          />

          {play && (
            <span className="absolute top-2.5 left-2.5 flex max-w-[calc(100%-1.25rem)] items-center gap-1.5 rounded-[4px] bg-ground/90 px-2 py-1 text-[12px] font-semibold text-ink">
              <span aria-hidden className={`size-1.5 shrink-0 rounded-full ${play.connected ? 'bg-ok' : 'bg-ember'}`} />
              <span className="truncate">{play.label}</span>
            </span>
          )}
          {locked && (
            <span className="absolute top-2.5 right-2.5 flex items-center gap-1 rounded-[4px] bg-ground/85 px-2 py-1 text-[12px] font-semibold text-ink/85">
              <Lock className="size-3 shrink-0" aria-hidden />
              Not owned
            </span>
          )}

          <div className="absolute inset-x-0 bottom-0 p-3 sm:p-4">
            <h3 className="line-clamp-2 text-[14px] leading-snug font-bold text-white [overflow-wrap:anywhere] sm:text-[16px]">
              {game.name}
            </h3>
            {game.developer && (
              <p className="mt-0.5 truncate text-[12px] text-ink/70 sm:text-[13px]">{game.developer}</p>
            )}
            {tags.length > 0 && (
              <div className="mt-2 flex h-[22px] flex-wrap gap-1.5 overflow-hidden">
                {tags.map((tag) => (
                  <span
                    key={tag}
                    className="inline-flex h-[22px] max-w-full items-center truncate rounded-[4px] border border-ink/45 px-1.5 text-[12px] font-semibold text-ink/90"
                  >
                    {tag}
                  </span>
                ))}
              </div>
            )}
            {/* A game without a rating keeps the line empty, so the names of a row stand level. */}
            {game.rating > 0 ? (
              <p className="tabular mt-2 flex items-center gap-1.5 font-sans text-[13px] font-semibold text-ink">
                <Star className="size-3.5 fill-ember text-ember" aria-hidden />
                {(game.rating / 10).toFixed(1)}
                <span className="sr-only"> out of 10</span>
              </p>
            ) : (
              <p aria-hidden className="mt-2 h-[19.5px]" />
            )}
          </div>
        </div>
      </ViewTransition>
    </Link>
  )
}
