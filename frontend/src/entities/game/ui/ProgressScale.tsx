import type { CSSProperties, ReactNode } from 'react'
import { useCounting } from '@/shared/lib/useCounting'
import { timeScale } from '../model/completion'
import './progressScale.css'

type Props = {
  gameName: string
  // Without hours the scale stands empty and says so.
  progress: { hours?: readonly number[]; playedMs: number }
  icon?: ReactNode
}

const clock = (hours: number) => {
  const minutes = Math.round(hours * 60)
  return [Math.floor(minutes / 60), minutes % 60] as const
}

// The time counts over to the next game's. Hours and minutes each go straight to their own new
// number: minutes that ran round the clock for every hour passed would only flicker. Minutes only
// one of the two times has fade in or out while they count.
function Hours({ value }: { value: number }) {
  const { shown, counting } = useCounting(clock(value))
  const [h = 0, m = 0] = shown
  const stays = clock(value)[1] > 0
  if (!counting && !stays) return <>{h}h</>
  return (
    <>
      {h > 0 && h + 'h '}
      <span className="game-minutes" data-leaving={!stays || undefined}>
        {h > 0 ? String(m).padStart(2, '0') : m}m
      </span>
    </>
  )
}

// Meant to stay on the page while the game changes: the marks travel and the numbers count, the
// labels and the track stand still.
export function ProgressScale({ gameName, progress: { hours, playedMs }, icon }: Props) {
  const { tiers, active, percent, summary } = timeScale(hours, playedMs)
  const known = active >= 0
  return (
    <section
      className="game-scale"
      aria-label={'How long to beat ' + gameName}
      data-icon={!!icon || undefined}
      data-unknown={!known || undefined}
    >
      <div>
        {icon}
        <h2>How long to beat</h2>
        {(playedMs > 0 || !known) && (
          <span key={summary} className="tabular" data-tier={tiers[active]?.label ?? ''}>
            {summary}
          </span>
        )}
      </div>
      <div
        className="game-track"
        role="progressbar"
        aria-label={gameName + ' playtime against estimates'}
        aria-valuenow={Math.round(percent)}
        aria-valuetext={summary}
      >
        {tiers.map(({ label }, i) => (
          <span key={label} data-tier={label}>
            <i style={{ width: Math.min(100, Math.max(0, percent * tiers.length - i * 100)) + '%' }} />
          </span>
        ))}
        {known && playedMs > 0 && (
          <b data-tier={tiers[active]!.label} style={{ '--at': percent + '%' } as CSSProperties} />
        )}
      </div>
      <dl>
        {tiers.map(({ end, label }, i) => (
          <div key={label} data-active={i <= active || undefined}>
            <dt>{label}</dt>
            <dd className="tabular">{end > 0 ? <Hours value={end} /> : '—'}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
