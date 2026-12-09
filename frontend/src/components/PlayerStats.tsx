import { useState, type ReactNode } from 'react'
import { onTvApp } from '../tvApp'
import type { Badge, Game, PlayerStats } from '../api/types'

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

function PixelCoin({ className = 'size-5', muted = false }: { className?: string; muted?: boolean }) {
  return <PixelArt grid={COIN} className={className} muted={muted} />
}

// A 12×12 picture of ember pixels: '#' ember, 'c' cut out in the ground's colour, '.' empty.
function PixelArt({ grid, className, muted = false }: { grid: string[]; className: string; muted?: boolean }) {
  return (
    <svg viewBox="0 0 12 12" shapeRendering="crispEdges" className={className} aria-hidden>
      {grid.flatMap((row, y) =>
        [...row].map((cell, x) =>
          cell === '.' ? null : (
            <rect
              key={`${x}-${y}`}
              x={x}
              y={y}
              width={1}
              height={1}
              className={cell === 'c' ? 'fill-ground' : muted ? 'fill-faint' : 'fill-ember'}
            />
          ),
        ),
      )}
    </svg>
  )
}

// Whole hours, or minutes under an hour.
const duration = (ms: number) => {
  const minutes = Math.floor(ms / 60_000)
  return minutes < 60 ? `${minutes} min` : `${Math.floor(minutes / 60)} h`
}

// The points and hours beside the name in the profile header.
export function StatsStrip({ stats }: { stats: PlayerStats }) {
  return (
    <dl className="flex items-center gap-5 text-[15px] sm:gap-6">
      <div
        className="flex items-center gap-2"
        title="Pixels: one per hour played, two per hour hosted, and each badge's reward"
      >
        <dt className="sr-only">Pixels</dt>
        <PixelCoin />
        <dd className="font-bold text-ink tabular-nums">{stats.points}</dd>
      </div>
      <Stat label="Played" value={duration(stats.playedMs)} />
      <Stat label="Hosted" value={duration(stats.hostedMs)} />
    </dl>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline gap-2">
      <dt className="text-[12px] font-semibold tracking-[0.08em] text-muted uppercase">{label}</dt>
      <dd className="font-semibold text-ink tabular-nums">{value}</dd>
    </div>
  )
}

const BADGES: Record<string, { name: string; unit: string }> = {
  'first-session': { name: 'First session', unit: '' },
  'player-10h': { name: '10 h played', unit: 'h' },
  'player-100h': { name: '100 h played', unit: 'h' },
  'host-10h': { name: '10 h hosted', unit: 'h' },
  'host-100h': { name: '100 h hosted', unit: 'h' },
  'first-guest': { name: 'First guest', unit: '' },
  'guests-5': { name: 'Five guests', unit: '' },
}

// Each badge's emblem, drawn like the coin: one ember, the sign cut in.
const EMBLEMS: Record<string, string[]> = {
  // A coin with the play sign.
  'first-session': [
    '....####....',
    '..########..',
    '.####c#####.',
    '.####cc####.',
    '#####ccc####',
    '#####cccc###',
    '#####cccc###',
    '#####ccc####',
    '.####cc####.',
    '.####c#####.',
    '..########..',
    '....####....',
  ],
  // A clock.
  'player-10h': [
    '....####....',
    '..########..',
    '.#####c####.',
    '.#####c####.',
    '######c#####',
    '######c#####',
    '######cccc##',
    '############',
    '.##########.',
    '.##########.',
    '..########..',
    '....####....',
  ],
  // A cup.
  'player-100h': [
    '..########..',
    '##.######.##',
    '#..######..#',
    '#..##cc##..#',
    '##.######.##',
    '...######...',
    '....####....',
    '.....##.....',
    '.....##.....',
    '....####....',
    '...######...',
    '...######...',
  ],
  // A house.
  'host-10h': [
    '.....##.....',
    '....####....',
    '...######...',
    '..########..',
    '.##########.',
    '############',
    '.##########.',
    '.##########.',
    '.####cc####.',
    '.####cc####.',
    '.####cc####.',
    '.####cc####.',
  ],
  // A castle.
  'host-100h': [
    '##.##..##.##',
    '##.##..##.##',
    '############',
    '############',
    '.##########.',
    '.###c##c###.',
    '.##########.',
    '.##########.',
    '.####cc####.',
    '.###cccc###.',
    '.###cccc###.',
    '.###cccc###.',
  ],
  // A player.
  'first-guest': [
    '....####....',
    '...######...',
    '...######...',
    '...######...',
    '....####....',
    '............',
    '..########..',
    '.##########.',
    '############',
    '############',
    '############',
    '############',
  ],
  // Two players.
  'guests-5': [
    '.###....###.',
    '#####..#####',
    '#####..#####',
    '#####..#####',
    '.###....###.',
    '............',
    '.####..####.',
    '#####..#####',
    '#####..#####',
    '#####..#####',
    '#####..#####',
    '#####..#####',
  ],
}

// The "Your play" section: favourite game, last session, guests and badges.
export function PlaySection({ stats, games }: { stats: PlayerStats; games: Game[] }) {
  const game = (id: string) => games.find((g) => g.id === id)
  const favorite = stats.favoriteGameId ? game(stats.favoriteGameId) : undefined
  const last = stats.last

  return (
    <section className="flex min-w-0 flex-col">
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Your play</h2>
      {stats.sessions === 0 ? (
        <p className="mt-1 text-[14px] text-muted">Play a game to start counting.</p>
      ) : (
        // Equal columns drift apart when this section is wide, so each column is as wide as its text.
        <dl className="mt-5 grid w-fit max-w-full gap-4 text-[15px] sm:grid-flow-col sm:grid-cols-[minmax(0,max-content)_minmax(0,max-content)] sm:grid-rows-2 sm:gap-x-12">
          {favorite && (
            <Row label="Favourite game" className="sm:row-span-2">
              <span className="flex min-w-0 items-center gap-3">
                {favorite.posterUrl && (
                  <img src={favorite.posterUrl} alt="" className="h-20 w-15 shrink-0 rounded-sm object-cover" />
                )}
                <span className="truncate">{favorite.name}</span>
              </span>
            </Row>
          )}
          {last && (
            <Row label="Last session">
              <span className="truncate">
                {game(last.gameId)?.name ?? 'A game'} · {duration(last.playedMs)} ·{' '}
                <span className="text-muted">
                  {last.endedAt.toLocaleDateString(undefined, { dateStyle: 'medium' })}
                </span>
              </span>
            </Row>
          )}
          <Row label="Your stations hosted">
            {stats.guests === 1 ? '1 other player' : `${stats.guests} other players`}
          </Row>
        </dl>
      )}
      {/* The TV's column has room for every badge in one row; a row cut short reads as a mistake. */}
      <ul
        className="mt-6 grid grid-cols-[repeat(auto-fill,minmax(88px,1fr))] gap-4"
        style={onTvApp() ? { gridTemplateColumns: `repeat(${stats.badges.length}, minmax(0, 1fr))` } : undefined}
      >
        {stats.badges.map((b) => (
          <BadgeItem key={b.id} badge={b} />
        ))}
      </ul>
    </section>
  )
}

function Row({ label, className = '', children }: { label: string; className?: string; children: ReactNode }) {
  return (
    <div className={`flex min-w-0 flex-col gap-1 ${className}`}>
      <dt className="text-[12px] font-semibold tracking-[0.08em] text-muted uppercase">{label}</dt>
      <dd className="min-w-0 text-ink">{children}</dd>
    </div>
  )
}

function BadgeItem({ badge }: { badge: Badge }) {
  const meta = BADGES[badge.id] ?? { name: badge.id, unit: '' }
  return (
    <li className="flex flex-col items-center gap-2 text-center" title={meta.name}>
      <span className={badge.earned ? '' : 'opacity-40 grayscale'}>
        <BadgeEmblem id={badge.id} />
      </span>
      {/* The name, the progress and the reward read as one caption under the emblem. */}
      <span className="flex flex-col items-center gap-0.5 leading-tight">
        <span className={`text-[12px] text-balance ${badge.earned ? 'text-ink' : 'text-muted'}`}>{meta.name}</span>
        {!badge.earned && (
          <span className="text-[12px] text-faint tabular-nums">
            {badge.progress} / {badge.goal}
            {meta.unit && ` ${meta.unit}`}
          </span>
        )}
        {badge.reward > 0 && (
          <span
            className={`flex items-center gap-1 text-[12px] font-semibold tabular-nums ${badge.earned ? 'text-ink' : 'text-faint'}`}
            title={badge.earned ? `Gave ${badge.reward} pixels` : `Gives ${badge.reward} pixels`}
          >
            <PixelCoin className="size-3" muted={!badge.earned} />+{badge.reward}
          </span>
        )}
      </span>
    </li>
  )
}

// The generated emblem when it is there, the drawn one until then; the coin for a badge without one.
function BadgeEmblem({ id }: { id: string }) {
  const [missing, setMissing] = useState(false)
  return (
    <span className="grid size-12 place-items-center">
      {missing ? (
        <PixelArt grid={EMBLEMS[id] ?? COIN} className="size-10" />
      ) : (
        <img
          src={`/badges/${id}.png`}
          alt=""
          className="size-12 [image-rendering:pixelated]"
          onError={() => setMissing(true)}
        />
      )}
    </span>
  )
}
