import { useQuery } from '@tanstack/react-query'
import { Trophy } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ago } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { gamesApi } from '@/shared/api/games'

// The heights the block needs: the count with its bar, and the latest unlocks under them.
const COUNT_PX = 56
const LATEST_PX = 112
// A player leafing through the list passes games by: Steam is asked about the one they stay on.
const SETTLE_MS = 350

// The player's Steam achievements, in the height the rows above leave. Too little of it, and the
// block is not there and Steam is not asked. The same goes for a game without achievements and for
// a profile that hides them: the pane is whole without this row.
export function Achievements({ gameId }: { gameId: string }) {
  const { user } = useMe()
  const box = useRef<HTMLDivElement>(null)
  const [room, setRoom] = useState(0)
  const [settled, setSettled] = useState('')
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => setRoom(entry!.contentRect.height))
    observer.observe(box.current!)
    return () => observer.disconnect()
  }, [])
  const fits = room >= COUNT_PX
  useEffect(() => {
    const timer = window.setTimeout(() => setSettled(gameId), SETTLE_MS)
    return () => window.clearTimeout(timer)
  }, [gameId])
  const { data } = useQuery({
    queryKey: ['achievements', gameId, user?.steamId],
    queryFn: ({ signal }) => gamesApi.achievements(gameId, signal),
    enabled: fits && settled === gameId,
    staleTime: 300000,
    retry: false,
  })
  const total = data?.total ?? 0
  const unlocked = data?.unlocked ?? 0
  return (
    <div ref={box} className="lib-room">
      {fits && total > 0 && (
        <section key={gameId} className="lib-earned" aria-label="Steam achievements">
          <div>
            <Trophy aria-hidden className="text-ember" size={16} />
            <h2>Achievements</h2>
            <span className="tabular">
              {unlocked} / {total}
            </span>
          </div>
          <progress aria-label="Achievements unlocked" max={total} value={unlocked} />
          {room >= LATEST_PX && !!data?.recent?.length && (
            <ul aria-label="Latest unlocked">
              {data.recent.map(({ name, unlockedAt }, i) => (
                <li key={i} title={name}>
                  <b>{name}</b>
                  {!!unlockedAt && <span>{ago(new Date(unlockedAt * 1000))}</span>}
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
    </div>
  )
}
