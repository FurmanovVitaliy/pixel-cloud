import { useQuery } from '@tanstack/react-query'
import { ChevronDown, Trophy } from 'lucide-react'
import { useLayoutEffect, useRef, useState } from 'react'
import { ago } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { gamesApi } from '@/shared/api/games'

export function Achievements({ gameId }: { gameId: string }) {
  const { user } = useMe()
  const [open, setOpen] = useState(false)
  const { data, isPending, isError, refetch } = useQuery({
    queryKey: ['achievements', gameId, user?.steamId],
    queryFn: ({ signal }) => gamesApi.achievements(gameId, signal),
    enabled: open,
    staleTime: 300000,
    retry: false,
  })
  const ref = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    if (open) ref.current?.scrollIntoView?.({ block: 'nearest' })
  }, [open, data, isError])
  const earned = data?.unlocked ?? 0
  return (
    <section className="lib-earned" ref={ref}>
      <button type="button" aria-label="Steam achievements" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Trophy aria-hidden className="text-ember" size={18} />
        <span className="flex-1 text-left">
          <span>Steam </span>achievements
        </span>
        {!!data?.total && (
          <span className="tabular text-muted">
            {earned} / {data.total}
          </span>
        )}
        <ChevronDown aria-hidden className={open ? 'rotate-180' : ''} size={16} />
      </button>
      {open &&
        (isPending ? (
          <p role="status">Loading achievements…</p>
        ) : data?.total ? (
          <>
            <progress aria-label="Achievements unlocked" max={data.total} value={earned} />
            {data.recent?.map(({ name, unlockedAt }, i) => (
              <div className="flex items-center gap-3" key={i}>
                <b className="flex-1">{name}</b>
                {!!unlockedAt && <span>{ago(new Date(unlockedAt * 1000))}</span>}
              </div>
            ))}
          </>
        ) : isError || !data ? (
          <div className="flex items-center justify-between gap-2">
            <span>Steam achievements unavailable</span>
            <button type="button" className="lib-tool" onClick={() => void refetch()}>
              Try again
            </button>
          </div>
        ) : (
          <p>No Steam achievements for this game.</p>
        ))}
    </section>
  )
}
