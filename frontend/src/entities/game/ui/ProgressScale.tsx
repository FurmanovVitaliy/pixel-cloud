import { formatHours, timeScale } from '../model/completion'
import './progressScale.css'

type Props = {
  gameName: string
  progress: { hours: readonly number[]; playedMs: number }
}

export function ProgressScale({ gameName, progress: { hours, playedMs } }: Props) {
  const { tiers, active, percent, summary } = timeScale(hours, playedMs)
  return (
    <section className="game-scale" aria-label={'How long to beat ' + gameName}>
      <div>
        <h2>How long to beat</h2>
        {playedMs > 0 && <span className="tabular">{summary}</span>}
      </div>
      <div
        className="game-track"
        role="progressbar"
        aria-label={gameName + ' playtime against estimates'}
        aria-valuenow={Math.round(percent)}
        aria-valuetext={summary}
      >
        {tiers.map(({ label }, i) => (
          <span key={label}>
            <i style={{ width: Math.min(100, Math.max(0, percent * tiers.length - i * 100)) + '%' }} />
          </span>
        ))}
        {playedMs > 0 && <b style={{ left: 'clamp(3px, ' + percent + '%, 100% - 3px)' }} />}
      </div>
      <dl>
        {tiers.map(({ end, label }, i) => (
          <div key={label} data-active={i <= active || undefined}>
            <dt>{label}</dt>
            <dd className="tabular">{formatHours(end)}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
