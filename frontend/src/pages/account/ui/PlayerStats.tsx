import { Clock3, Server } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { AccountPanel } from './AccountPanel'
import { onTvApp } from '@/shared/lib/tvApp'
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

function duration(ms: number, precise = false) {
  const minutes = Math.floor(ms / 60_000)
  if (minutes < 60) return minutes + ' min'
  return Math.floor(minutes / 60) + ' h' + (precise && minutes % 60 ? ' ' + (minutes % 60) + ' min' : '')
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
      <Stat icon={<Clock3 aria-hidden />} label="Played" value={stats && duration(stats.playedMs)} />
      <Stat icon={<Server aria-hidden />} label="Hosted" value={stats && duration(stats.hostedMs)} />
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
        trigger={
          <>
            <span className={earned ? 'earned' : 'locked'}>{emblem}</span>
            <span className={earned ? 'text-balance' : 'sr-only'}>{name}</span>
            {!earned && (
              <>
                <span className="tabular text-muted">
                  {progress} / {goal}
                  {reward > 0 && <span className="badge-value"> · +{reward}</span>}
                </span>
                <span className="badge-progress">
                  <i style={{ width: Math.min(100, (100 * progress) / Math.max(1, goal)) + '%' }} />
                </span>
              </>
            )}
          </>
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

function FeaturedGame({ stats, games }: { stats: PlayerStats; games: Game[] }) {
  const { last } = stats
  const recent = games.find((g) => g.id === last?.gameId)
  const favorite = games.find((g) => g.id === stats.favoriteGameId)
  const game = favorite ?? recent
  const art = game?.screenshots?.[0]
  return (
    <Link to={game ? '/game/' + game.id : '/library'} className="account-game" data-pad-landing>
      {art && (
        <img
          className="game-scene"
          src={sized(art, 'screenshot_big')}
          alt=""
          onError={(e) => {
            e.currentTarget.hidden = true
          }}
        />
      )}
      {game?.posterUrl && (
        <img
          className="game-poster"
          src={sized(game.posterUrl, 'cover_big')}
          alt=""
          onError={(e) => {
            e.currentTarget.hidden = true
          }}
        />
      )}
      <span className="relative min-w-0 flex-1">
        <span className="text-[13px] font-semibold text-muted">
          {favorite ? 'Favourite game' : game ? 'Last played' : 'Library'}
        </span>
        <strong title={game?.name} className="line-clamp-2 [overflow-wrap:anywhere]">
          {game?.name ?? 'Choose a game'}
        </strong>
        {last ? (
          <span className="block truncate text-[13px] text-muted" title={last.endedAt.toLocaleString()}>
            Last session{last.gameId !== game?.id && ' · ' + (recent?.name ?? 'Another game')} ·{' '}
            {duration(last.playedMs, true)}
          </span>
        ) : !stats.sessions && !game ? (
          <span className="text-[13px] text-muted">Play to unlock your first badge.</span>
        ) : null}
      </span>
      <span className="relative text-ember">
        <PixelArrow compact />
      </span>
    </Link>
  )
}

export function PlaySection({ stats, games, loading }: { stats?: PlayerStats; games: Game[]; loading?: boolean }) {
  const awards = stats?.badges ?? []
  const earned = awards.filter((b) => b.earned).length
  return (
    <section className="min-w-0">
      <div className="flex items-baseline justify-between gap-3">
        <h2>Your play</h2>
        {stats && stats.guests > 0 && (
          <span className="text-[13px] text-muted">
            {stats.guests} {stats.guests === 1 ? 'guest' : 'guests'} hosted
          </span>
        )}
      </div>
      {stats && (!loading || !stats.sessions) ? (
        <FeaturedGame stats={stats} games={games} />
      ) : (
        <div role="status" aria-label="Loading play stats" className="account-game skeleton" />
      )}
      <div className="account-shelf">
        <div className="flex items-center justify-between">
          <h3>Badges</h3>
          {awards.length > 0 && (
            <span className="tabular flex items-center gap-2 text-[14px] font-semibold text-muted">
              <span className="flex gap-1" aria-hidden>
                {awards.map((b, i) => (
                  <i key={b.id} className={`size-1.5 ${i < earned ? 'bg-ember' : 'bg-line-hover'}`} />
                ))}
              </span>
              {earned} / {awards.length}
            </span>
          )}
        </div>
        <ul className="account-badges" data-tv={onTvApp() || undefined}>
          {stats
            ? awards.map((b) => <BadgeItem key={b.id} badge={b} />)
            : Object.keys(badges).map((id) => <li key={id} className="skeleton rounded-xl" />)}
        </ul>
      </div>
    </section>
  )
}
