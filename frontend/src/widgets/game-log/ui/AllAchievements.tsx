import { RefreshCw, Search } from 'lucide-react'
import { useRef, useState, type CSSProperties, type ReactNode } from 'react'
import {
  ago,
  listAchievements,
  percentOf,
  type AchievementOrder,
  type AchievementShow,
  type useAchievements,
} from '@/entities/game'
import type { SteamAchievements } from '@/shared/api/types'
import { useCounting } from '@/shared/lib/useCounting'
import { usePad } from '@/shared/pad/bindings'
import { Panel } from '@/shared/ui/Panel'
import { AchievementRow } from './AchievementRow'
import './achievements.css'

type Query = ReturnType<typeof useAchievements>

function Updated({ query }: { query: Query }) {
  return (
    <button
      type="button"
      className="ach-refresh"
      aria-label="Refresh achievements"
      disabled={query.isFetching}
      onClick={() => void query.refetch()}
    >
      <span>{'Updated ' + ago(new Date(query.dataUpdatedAt))}</span>
      <RefreshCw aria-hidden data-busy={query.isFetching || undefined} />
    </button>
  )
}

export function Running({ values }: { values: number[] }) {
  return useCounting(values).shown.join('/')
}

export function Progress({ data }: { data: SteamAchievements }) {
  return (
    <progress className="ach-progress" aria-label="Achievements unlocked" max={data.total} value={data.unlocked ?? 0} />
  )
}

const SHOWS: AchievementShow[] = ['All', 'Unlocked', 'Locked']
const ORDERS: AchievementOrder[] = ['Recent first', 'Rarest first']
const beside = <T,>(all: T[], now: T, by: 1 | -1) => all[(all.indexOf(now) + by + all.length) % all.length]!

function List({ query, data }: { query: Query; data: SteamAchievements }) {
  const [show, setShow] = useState<AchievementShow>('All')
  const [order, setOrder] = useState<AchievementOrder>('Recent first')
  const [search, setSearch] = useState('')
  const unlocked = data.unlocked ?? 0
  const counts = { All: data.total, Unlocked: unlocked, Locked: data.total - unlocked }
  const found = listAchievements(data.items ?? [], show, order, search)
  const root = useRef<HTMLDivElement>(null)
  const turnShow = (by: 1 | -1) => () => setShow(beside(SHOWS, show, by))
  const turnOrder = (by: 1 | -1) => () => setOrder(beside(ORDERS, order, by))
  usePad(
    root,
    { lb: turnShow(-1), rb: turnShow(1), lt: turnOrder(-1), rt: turnOrder(1) },
    { hints: { lb: 'Filter', lt: 'Sort' } },
  )
  return (
    <div ref={root} className="ach-all">
      <div className="ach-line">
        <Progress data={data} />
        <b className="tabular">
          {unlocked}/{data.total} · {percentOf(data)}
        </b>
        <Updated query={query} />
      </div>
      <div className="ach-tools">
        <div role="group" aria-label="Show" data-pad-skip>
          {SHOWS.map((name) => (
            <button key={name} type="button" aria-pressed={show === name} onClick={() => setShow(name)}>
              {name} <small className="tabular">{counts[name]}</small>
            </button>
          ))}
        </div>
        <div role="group" aria-label="Order" data-pad-skip>
          {ORDERS.map((name) => (
            <button key={name} type="button" aria-pressed={order === name} onClick={() => setOrder(name)}>
              {name.split(' ')[0]}
              <span> first</span>
            </button>
          ))}
        </div>
        <label>
          <Search aria-hidden />
          <input
            type="search"
            aria-label="Search achievements"
            placeholder="Search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
      </div>
      <ul className="ach-list" style={{ '--rows': data.items?.length ?? 0 } as CSSProperties}>
        {found.map((item, i) => (
          <AchievementRow key={item.name + i} item={item} />
        ))}
      </ul>
      {found.length === 0 && <p className="ach-none">Nothing found.</p>}
    </div>
  )
}

// Every achievement of the game in a window over the page; the player stays on the site.
export function AllAchievements({
  gameName,
  query,
  data,
  trigger,
  className,
}: {
  gameName: string
  query: Query
  data: SteamAchievements
  trigger: ReactNode
  className: string
}) {
  return (
    <Panel
      wide
      title={gameName + ': achievements'}
      label="View all achievements"
      className={className}
      padSkip
      trigger={trigger}
    >
      <List query={query} data={data} />
    </Panel>
  )
}
