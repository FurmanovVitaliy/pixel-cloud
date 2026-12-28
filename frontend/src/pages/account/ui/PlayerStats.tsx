import { playDuration } from '@/entities/game'
import { Clock3, Server } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { AccountPanel } from './AccountPanel'
import { sized } from '@/shared/api/games'
import type { Badge, Game, PlayerStats } from '@/shared/api/types'
import { pixelPaths } from '@/shared/lib/pixelPaths'

// The pixel coin: an octagon of ember pixels with a cent sign cut in.
// '#' is the coin, 'c' the sign.
const COIN = [
  '....####....',
  '..########..',
  '.#####c####.',
  '.###ccccc##.',
  '###c########',
  '###c########',
  '###c########',
  '###c########',
  '.###ccccc##.',
  '.#####c####.',
  '..########..',
  '....####....',
]

function Coin() {
  const { fill, cut } = pixelPaths(COIN)
  return (
    <svg viewBox="0 0 12 12" shapeRendering="crispEdges" width="24" height="24" aria-hidden>
      <path d={fill} className="fill-ember" />
      <path d={cut} className="fill-ground" />
    </svg>
  )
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
    <Coin />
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
          <span className={earned ? 'earned' : 'locked'} title={name}>
            {emblem}
          </span>
        }
      >
        <div className="my-4 grid place-items-center gap-4 text-center">
          <div className="[&>img]:size-24">{emblem}</div>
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

function GameLink({ game, label, last }: { game: Game; label: string; last?: PlayerStats['last'] }) {
  return (
    <Link state={{ fromCollection: true }} to={'/game/' + game.id} className="account-game">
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

function PlayGames({ stats, games }: { stats: PlayerStats; games: Game[] }) {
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
        />
      )}
      {recent && !same && <GameLink game={recent} label="Last played" last={last} />}
      {!favorite && !recent && (
        <Link to="/library" className="account-game">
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

export function PlaySection({ stats, games, loading }: { stats?: PlayerStats; games: Game[]; loading?: boolean }) {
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
      <div className="account-list account-summary">
        {stats && (!loading || !stats.sessions) ? (
          <PlayGames stats={stats} games={games} />
        ) : (
          <div role="status" aria-label="Loading play stats" className="skeleton min-h-12 flex-1 rounded-xl" />
        )}
        <BadgeShelf stats={stats} />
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
