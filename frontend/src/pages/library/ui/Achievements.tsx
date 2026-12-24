import { Trophy } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { ago, listAchievements, useAchievements, type PlayState } from '@/entities/game'
import { Swap } from '@/shared/ui/Swap'
import { Running, useLast } from '@/widgets/game-log'

// A player leafing through the list passes games by: Steam is asked about the one they stay on.
const SETTLE_MS = 350

// Why there is no count, in a word and in a sentence.
const NONE: Record<'none' | 'not-owned' | 'unlinked' | 'unknown', [string, string]> = {
  none: ['None', 'This game has no Steam achievements.'],
  'not-owned': ['Not owned', 'They appear here once the game is in your Steam library.'],
  unlinked: ['Unknown', 'They appear here once your Steam account is linked.'],
  unknown: ['Unknown', 'The game may have none, or your Steam privacy settings hide them.'],
}

// The player's Steam achievements beside the time scale, drawn as one more scale so the two keep one
// height: a count, a bar and the latest unlocks. The block has its place for every game and says why
// when there is nothing to count. Where the styles leave it out, Steam is not asked.
export function Achievements({ gameId, state }: { gameId: string; state: PlayState }) {
  const box = useRef<HTMLElement>(null)
  const [shown, setShown] = useState(false)
  const [settled, setSettled] = useState('')
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => setShown(entry!.contentRect.height > 0))
    observer.observe(box.current!)
    return () => observer.disconnect()
  }, [])
  useEffect(() => {
    const timer = window.setTimeout(() => setSettled(gameId), SETTLE_MS)
    return () => window.clearTimeout(timer)
  }, [gameId])
  const owned = state === 'owned'
  const { data, isPending } = useAchievements(gameId, owned && shown && settled === gameId)
  const told = data?.total ? data : undefined
  const last = useLast(told)
  const asking = owned && isPending
  const why = owned
    ? data?.total === 0
      ? 'none'
      : 'unknown'
    : state in NONE
      ? (state as keyof typeof NONE)
      : 'unknown'
  const [word, sentence] = NONE[why]
  const { total = 0, unlocked = 0 } = (told ?? (asking && last)) || {}
  const latest = listAchievements(told?.items ?? [], 'Unlocked').slice(0, 2)
  return (
    <section ref={box} className="game-scale lib-earned" data-icon aria-label="Steam achievements">
      <div>
        <Trophy aria-hidden className="text-ember" size={16} />
        <h2>Achievements</h2>
        {total > 0 ? (
          <span className="ach-told tabular" data-asking={asking || undefined} aria-hidden={asking || undefined}>
            <Running values={[unlocked, total]} />
          </span>
        ) : (
          !asking && <span>{word}</span>
        )}
      </div>
      <div
        className="game-track"
        role="progressbar"
        aria-label="Achievements unlocked"
        aria-valuemax={total}
        aria-valuenow={unlocked}
      >
        <span style={{ '--tier': 'var(--color-ember)' } as CSSProperties}>
          <i style={{ width: total ? (100 * unlocked) / total + '%' : 0 }} />
        </span>
      </div>
      <div className="swaps">
        <Swap id={asking ? undefined : gameId}>
          {latest.length > 0 ? (
            <ul aria-label="Latest unlocked">
              {latest.map(({ name, unlockedAt }, i) => (
                <li key={i} title={name}>
                  <span>{unlockedAt ? ago(new Date(unlockedAt * 1000)) : 'Unlocked'}</span>
                  <b>{name}</b>
                </li>
              ))}
            </ul>
          ) : (
            <p>{told ? 'Nothing unlocked yet.' : sentence}</p>
          )}
        </Swap>
      </div>
    </section>
  )
}
