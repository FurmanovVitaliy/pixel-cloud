import { useLayoutEffect, useRef, useState } from 'react'
import { isRare, listAchievements, percentOf, type useAchievements } from '@/entities/game'
import type { Game, SteamAchievement, SteamAchievements } from '@/shared/api/types'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { fitRows } from '../model/fitRows'
import { useLast } from '../model/useLast'
import { AchievementRow } from './AchievementRow'
import { AllAchievements, Progress, Running, Updated } from './AllAchievements'
import { Swap } from './Swap'
import './homeAchievements.css'

type Query = ReturnType<typeof useAchievements>

// A line of text and a rarity need this many heights of a row; two such columns fit twice as many.
const SPLIT_FROM = 11.5

const NO_ROOM = { height: 0, row: 1, heading: 1, split: false }

// How many rows stand in the block is counted from the height its frame leaves them.
function useRoom() {
  const rows = useRef<HTMLDivElement>(null)
  const [room, setRoom] = useState(NO_ROOM)
  useLayoutEffect(() => {
    const box = rows.current!
    const measure = () => {
      const style = getComputedStyle(box)
      const row = parseFloat(style.getPropertyValue('--ach-row')) || 54
      const heading = parseFloat(style.getPropertyValue('--ach-heading')) || 34
      const next = { height: box.clientHeight, row, heading, split: box.clientWidth >= SPLIT_FROM * row }
      setRoom((now) => (JSON.stringify(now) === JSON.stringify(next) ? now : next))
    }
    const observer = new ResizeObserver(measure)
    observer.observe(box)
    return () => observer.disconnect()
  }, [])
  return { rows, room }
}

function Kind({ title, items }: { title: string; items: SteamAchievement[] }) {
  if (items.length === 0) return null
  return (
    <div>
      <h3>{title}</h3>
      <ul>
        {items.map((item, i) => (
          <AchievementRow key={item.name + i} item={item} />
        ))}
      </ul>
    </div>
  )
}

// Stays while the game changes: the bar and the count run to the next game's, the rows dissolve into
// its rows. Without data Steam is still being asked, and last is what was told before.
function Told({
  game,
  query,
  data,
  last,
}: {
  game: Game
  query: Query
  data?: SteamAchievements
  last?: SteamAchievements
}) {
  const { rows, room } = useRoom()
  const id = data && game.id
  const items = data?.items ?? []
  const unlocked = listAchievements(items, 'Unlocked')
  const locked = listAchievements(items, 'Locked')
  const rare = unlocked.filter(isRare).length
  const fit = fitRows(room.height, unlocked.length, locked.length, room)
  return (
    <>
      <div className="ach-line tabular">
        <Progress data={last} />
        <span className="home-swaps">
          <Swap as="span" id={id}>
            {data && percentOf(data)}
            {rare > 0 && ' · ' + rare + ' rare'}
          </Swap>
        </span>
      </div>
      <div ref={rows} className="ach-room home-swaps">
        <Swap id={id}>
          <div className="ach-kinds" data-split={(room.split && fit.next > 0) || undefined}>
            <Kind title="Recently unlocked" items={unlocked.slice(0, fit.recent)} />
            <Kind title="Up next" items={locked.slice(0, fit.next)} />
          </div>
        </Swap>
      </div>
      <footer>
        {last && (
          <span className="ach-told" data-asking={!data || undefined} inert={!data}>
            <AllAchievements
              gameName={game.name}
              query={query}
              data={last}
              className="ach-view tabular"
              trigger={
                <>
                  View all <Running values={[last.total]} /> <PixelArrow compact />
                </>
              }
            />
          </span>
        )}
        <Updated query={query} words={data ? undefined : 'Asking Steam…'} />
      </footer>
    </>
  )
}

export function HomeAchievements({ game, owned, query }: { game: Game; owned: boolean; query: Query }) {
  const data = query.data && query.data.total > 0 ? query.data : undefined
  const last = useLast(data)
  const quiet = !data && !query.isLoading
  const why =
    !game.steamAppId || query.data?.total === 0
      ? 'This game has no Steam achievements.'
      : !owned
        ? 'They appear here once the game is in your Steam library.'
        : 'Steam did not tell them. They need public game details in your Steam privacy settings.'
  return (
    <section className="home-block ach" aria-label="Achievements" data-quiet={quiet || undefined}>
      <h2>
        Achievements
        {last && (
          <span className="ach-told tabular" data-asking={!data || undefined} aria-hidden={!data}>
            <Running values={[last.unlocked ?? 0, last.total]} />
          </span>
        )}
      </h2>
      <div className="home-card home-swaps">
        <Swap id={quiet ? why : 'told'}>
          {quiet ? <p className="ach-none">{why}</p> : <Told game={game} query={query} data={data} last={last} />}
        </Swap>
      </div>
    </section>
  )
}
