import { gamePictures, largeShot, playDuration, useBanner } from '@/entities/game'
import { Clock3, Server } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { Link } from 'react-router'
import { AccountPanel } from './AccountPanel'
import { sized } from '@/shared/api/games'
import type { Badge, Game, PlayerStats } from '@/shared/api/types'
import { FadeImage } from '@/shared/ui/FadeImage'
import coin from './pixel-coin.png'

// The coin pixels are counted in: a pixel stamped on it, drawn on a grid of 16.
function Coin({ size = 16 }: { size?: number }) {
  return <img src={coin} alt="" width={size} height={size} className="[image-rendering:pixelated]" />
}

function Stat({ icon, label, value }: { icon: ReactNode; label: string; value: ReactNode }) {
  return (
    <div>
      <dt>
        {icon}
        {label}
      </dt>
      <dd>{value ?? <span className="skeleton block h-5 w-12 rounded" />}</dd>
    </div>
  )
}

export function StatsStrip({ stats }: { stats?: PlayerStats }) {
  return (
    <dl className="account-stats tabular">
      <Stat icon={<Coin />} label="Pixels" value={stats?.points} />
      <Stat icon={<Clock3 aria-hidden />} label="Played" value={stats && playDuration(stats.playedMs)} />
      <Stat icon={<Server aria-hidden />} label="Hosted" value={stats && playDuration(stats.hostedMs)} />
    </dl>
  )
}

const badges: Record<string, [string, string]> = {
  'first-session': ['First session', 'Play your first game on PixelCloud.'],
  'player-10h': ['10 h played', 'Play games for 10 hours.'],
  'player-100h': ['100 h played', 'Play games for 100 hours.'],
  'host-10h': ['10 h hosted', 'Host games on your stations for 10 hours.'],
  'host-100h': ['100 h hosted', 'Host games on your stations for 100 hours.'],
  'first-guest': ['First guest', 'Host another player on your station.'],
  'guests-5': ['Five guests', 'Host five different players on your stations.'],
}

function BadgeItem({ badge }: { badge: Badge }) {
  const { id, earned, reward, goal, progress } = badge
  const [name, detail] = badges[id] ?? [id, '']
  const emblem = badges[id] ? (
    <img src={`/badges/${id}.png`} alt="" width={48} height={48} className="[image-rendering:pixelated]" />
  ) : (
    <Coin size={32} />
  )
  return (
    <li>
      <AccountPanel
        className="account-badge"
        title={name}
        padKey={'badge:' + id}
        padAction="Badge details"
        label={name + (earned ? ', unlocked' : ', ' + progress + ' / ' + goal)}
        trigger={
          <>
            <span className={earned ? 'earned' : 'locked'} title={name}>
              {emblem}
            </span>
            {/* Seen where the card has the room. */}
            <span className="account-badge-words">
              <strong className="truncate">{name}</strong>
              <span className={`tabular ${earned ? 'text-ember' : 'text-muted'}`}>
                {earned ? 'Unlocked' : `${progress} / ${goal}`}
              </span>
              <span className="account-badge-detail">{detail}</span>
              {!earned && <i style={{ '--done': goal > 0 ? progress / goal : 0 } as CSSProperties} />}
            </span>
          </>
        }
      >
        <div className="my-4 grid place-items-center gap-4 text-center">
          <div className="account-badge-emblem [&>img]:size-24">{emblem}</div>
          <p>{detail}</p>
          <strong className={earned ? 'text-ember' : 'text-muted'}>
            {earned ? 'Unlocked' : `${progress} / ${goal}`}
            {reward > 0 && ` · +${reward} pixels`}
          </strong>
        </div>
      </AccountPanel>
    </li>
  )
}

// Steam's wide picture of the game behind its words, or the game's own art where Steam has none.
function Banner({ game }: { game: Game }) {
  const banner = useBanner(game.steamAppId)
  const { back } = gamePictures(game.screenshots)
  const src = banner?.url ?? (banner === null && back ? largeShot(back) : undefined)
  return (
    <span className="account-banner" aria-hidden>
      {src && <FadeImage src={src} cors={!!banner} focus={banner?.focus} />}
    </span>
  )
}

type GameLinkProps = { game: Game; label: string; last?: PlayerStats['last']; banner: boolean }

function GameLink({ game, label, last, banner }: GameLinkProps) {
  return (
    <Link to={'/game/' + game.id} className="account-game">
      {banner && <Banner game={game} />}
      {game.posterUrl && (
        <img
          className="game-poster"
          src={sized(game.posterUrl, 'cover_small')}
          alt=""
          onError={(e) => {
            e.currentTarget.hidden = true
          }}
        />
      )}
      <span className="min-w-0">
        <span className="block text-[13px] text-muted">{label}</span>
        <strong className="block truncate" title={game.name}>
          {game.name}
        </strong>
        {last && (
          <span className="block text-[13px] text-muted" title={last.endedAt.toLocaleString()}>
            {playDuration(last.playedMs, true)}
          </span>
        )}
      </span>
    </Link>
  )
}

function PlayGames({ stats, games, banners }: { stats: PlayerStats; games: Game[]; banners: boolean }) {
  const { last } = stats
  const recent = games.find((g) => g.id === last?.gameId)
  const favorite = games.find((g) => g.id === stats.favoriteGameId)
  const same = favorite && favorite === recent
  return (
    <div className="account-games">
      {favorite && (
        <GameLink
          game={favorite}
          label={same ? 'Favourite · Last played' : 'Favourite game'}
          last={same ? last : null}
          banner={banners}
        />
      )}
      {recent && !same && <GameLink game={recent} label="Last played" last={last} banner={banners} />}
      {!favorite && !recent && (
        <Link to="/library" className="account-game" data-empty>
          <span>
            <strong>Choose a game</strong>
            {!stats.sessions && <span className="block text-[13px] text-muted">Play to unlock your first badge.</span>}
          </span>
        </Link>
      )}
      {last && !recent && (
        <span className="self-center text-[13px] text-muted" title={last.endedAt.toLocaleString()}>
          Last session · {playDuration(last.playedMs, true)}
        </span>
      )}
    </div>
  )
}

// Whether the card has a place for the banners: accountPlay.css tells by the height the page has left. They
// are large, so they are not asked for before.
function useBanners(room: RefObject<HTMLElement | null>) {
  const [banners, setBanners] = useState(false)
  useLayoutEffect(() => {
    const card = room.current?.firstElementChild
    if (!card) return
    const measure = () => setBanners(getComputedStyle(card).getPropertyValue('--banners').trim() === '1')
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(room.current!)
    return () => observer.disconnect()
  }, [room])
  return banners
}

export function PlaySection({ stats, games, loading }: { stats?: PlayerStats; games: Game[]; loading?: boolean }) {
  const room = useRef<HTMLDivElement>(null)
  const banners = useBanners(room)
  return (
    <section data-pad-column className="account-play">
      <div className="account-head">
        <h2>Your play</h2>
        {stats && stats.guests > 0 && (
          <span className="text-[13px] text-muted">
            {stats.guests} {stats.guests === 1 ? 'guest' : 'guests'} hosted
          </span>
        )}
      </div>
      <div ref={room} className="account-play-room">
        <div className="account-list account-summary">
          {stats && (!loading || !stats.sessions) ? (
            <PlayGames stats={stats} games={games} banners={banners} />
          ) : (
            <div role="status" aria-label="Loading play stats" className="skeleton min-h-12 flex-1 rounded-xl" />
          )}
          <BadgeShelf stats={stats} />
        </div>
      </div>
    </section>
  )
}

function BadgeShelf({ stats }: { stats?: PlayerStats }) {
  const awards = stats ? [...stats.badges].sort((a, b) => Number(b.earned) - Number(a.earned)) : []
  const earned = awards.filter((b) => b.earned).length
  if (stats && !awards.length) return null
  return (
    <div className="account-shelf">
      <div className="account-badge-count">
        <h3 className="text-[13px] text-muted">PixelCloud badges</h3>
        {stats && (
          <strong className="tabular">
            {earned} / {awards.length}
          </strong>
        )}
      </div>
      <ul className="account-badges">
        {stats
          ? awards.map((b) => <BadgeItem key={b.id} badge={b} />)
          : Object.keys(badges).map((id) => <li key={id} className="skeleton rounded-xl" />)}
      </ul>
    </div>
  )
}
