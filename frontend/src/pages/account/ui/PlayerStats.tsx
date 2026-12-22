import { useState, type ReactNode } from 'react'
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

function PixelCoin({ className = 'size-5', muted = false }: { className?: string; muted?: boolean }) {
  return <PixelArt grid={COIN} className={className} muted={muted} />
}

// A 12×12 picture of ember pixels: '#' ember, 'c' cut out in the ground's colour, '.' empty. Each
// colour is one path of the row runs of its pixels, not a rect per pixel: the account page shows a
// dozen of these, and a rect each made it a page of two thousand nodes.
function PixelArt({ grid, className, muted = false }: { grid: string[]; className: string; muted?: boolean }) {
  const { fill, cut } = pixelPaths(grid)
  return (
    <svg viewBox="0 0 12 12" shapeRendering="crispEdges" className={className} aria-hidden>
      <path d={fill} className={muted ? 'fill-faint' : 'fill-ember'} />
      {cut && <path d={cut} className="fill-ground" />}
    </svg>
  )
}

// Whole hours, or minutes under an hour.
const duration = (ms: number) => {
  const minutes = Math.floor(ms / 60_000)
  return minutes < 60 ? `${minutes} min` : `${Math.floor(minutes / 60)} h`
}

// The points and hours beside the name in the profile header.
// Without stats (on their way) the strip stands on PENDING_STATS; the page keeps it unseen.
export function StatsStrip({ stats = PENDING_STATS }: { stats?: PlayerStats }) {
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

// What the stats stand on while they are on their way: nothing played and every badge the page
// knows. Drawn unseen, it holds their place, so the page does not move down when they come.
const PENDING_STATS: PlayerStats = {
  playedMs: 0,
  hostedMs: 0,
  sessions: 0,
  favoriteGameId: '',
  last: null,
  guests: 0,
  points: 0,
  badges: Object.keys(BADGES).map((id) => ({ id, progress: 0, goal: 1, earned: false, reward: 10 })),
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
// Without stats (on their way) the section holds its place unseen.
export function PlaySection({ stats: given, games }: { stats?: PlayerStats; games: Game[] }) {
  const pending = !given
  const stats = given ?? PENDING_STATS
  const game = (id: string) => games.find((g) => g.id === id)
  const favorite = stats.favoriteGameId ? game(stats.favoriteGameId) : undefined
  const last = stats.last

  return (
    <section
      aria-hidden={pending || undefined}
      inert={pending}
      // In one column (a phone, a tablet) the section stands in the middle, as the stats strip
      // over it does; beside the other column it keeps to the left edge like its neighbours.
      className={`flex min-w-0 flex-col max-lg:items-center max-lg:text-center ${pending ? 'invisible' : ''}`}
    >
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Your play</h2>
      {stats.sessions === 0 ? (
        <p className="mt-1 text-[14px] text-muted">Play a game to start counting.</p>
      ) : (
        // Equal columns drift apart when this section is wide, so each column is as wide as its text.
        <dl className="mt-5 grid w-fit max-w-full gap-4 text-[15px] max-lg:justify-items-center sm:grid-flow-col sm:grid-cols-[minmax(0,max-content)_minmax(0,max-content)] sm:grid-rows-2 sm:gap-x-12">
          {favorite && (
            <Row label="Favourite game" className="sm:row-span-2">
              {/* The poster stands as tall as the column beside it; the name takes up to three lines,
                  broken after a colon first (a title and its subtitle), then between words. */}
              <span className="flex min-w-0 items-center gap-3">
                {favorite.posterUrl && (
                  <img
                    src={sized(favorite.posterUrl, 'cover_big')}
                    alt=""
                    className="h-28 w-21 shrink-0 rounded-sm object-cover"
                  />
                )}
                <span className="line-clamp-3 min-w-0 text-balance">
                  {favorite.name.split(/(?<=:)\s+/).map((part) => (
                    <span key={part} className="block">
                      {part}
                    </span>
                  ))}
                </span>
              </span>
            </Row>
          )}
          {last && (
            <Row label="Last session">
              {/* A narrow column wraps the line; the date moves down whole. */}
              <span className="[overflow-wrap:anywhere]">
                {game(last.gameId)?.name ?? 'A game'} · {duration(last.playedMs)} ·{' '}
                <span className="whitespace-nowrap text-muted">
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
      {/* In one column the badges wrap round the middle, so a last row of one is not left behind on
          the left. Three of them (100px) and their gaps fit the column of a 375px phone (335px). */}
      <ul
        className="mt-6 grid grid-cols-[repeat(auto-fill,minmax(88px,1fr))] gap-4 max-lg:flex max-lg:flex-wrap max-lg:justify-center max-lg:gap-x-3"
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
    <div className={`flex min-w-0 flex-col gap-1 max-lg:items-center ${className}`}>
      <dt className="text-[12px] font-semibold tracking-[0.08em] text-muted uppercase">{label}</dt>
      <dd className="min-w-0 text-ink">{children}</dd>
    </div>
  )
}

function BadgeItem({ badge }: { badge: Badge }) {
  const meta = BADGES[badge.id] ?? { name: badge.id, unit: '' }
  return (
    <li className="flex flex-col items-center gap-2 text-center max-lg:w-[100px]" title={meta.name}>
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
