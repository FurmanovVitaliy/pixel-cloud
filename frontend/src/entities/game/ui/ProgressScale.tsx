import { useEffect, useRef, useState } from 'react'
import { timeScale } from '../model/completion'
import './progressScale.css'

type Props = {
  gameName: string
  progress: { hours: readonly number[]; playedMs: number }
}

const COUNT_MS = 600

const clock = (hours: number) => {
  const minutes = Math.round(hours * 60)
  return { h: Math.floor(minutes / 60), m: minutes % 60 }
}

// The time counts over to the next game's. Hours and minutes each go straight to their own new
// number: minutes that ran round the clock for every hour passed would only flicker. Minutes only
// one of the two times has fade in or out while they count.
function Hours({ value }: { value: number }) {
  const [shown, setShown] = useState(() => clock(value))
  const [counting, setCounting] = useState(false)
  const at = useRef(shown)
  useEffect(() => {
    const from = at.current
    const to = clock(value)
    if (from.h === to.h && from.m === to.m) return
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    const start = performance.now()
    let frame = requestAnimationFrame(function step(now) {
      const t = still ? 1 : Math.min(1, Math.max(0, (now - start) / COUNT_MS))
      const eased = 1 - (1 - t) ** 3
      at.current = {
        h: Math.round(from.h + (to.h - from.h) * eased),
        m: Math.round(from.m + (to.m - from.m) * eased),
      }
      setShown(at.current)
      setCounting(t < 1)
      if (t < 1) frame = requestAnimationFrame(step)
    })
    return () => cancelAnimationFrame(frame)
  }, [value])

  const { h, m } = shown
  const stays = clock(value).m > 0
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
export function ProgressScale({ gameName, progress: { hours, playedMs } }: Props) {
  const { tiers, active, percent, summary } = timeScale(hours, playedMs)
  return (
    <section className="game-scale" aria-label={'How long to beat ' + gameName}>
      <div>
        <h2>How long to beat</h2>
        {playedMs > 0 && (
          <span key={summary} className="tabular" data-tier={tiers[active]!.label}>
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
        {playedMs > 0 && (
          <b data-tier={tiers[active]!.label} style={{ left: 'clamp(5px, ' + percent + '%, 100% - 5px)' }} />
        )}
      </div>
      <dl>
        {tiers.map(({ end, label }, i) => (
          <div key={label} data-active={i <= active || undefined}>
            <dt>{label}</dt>
            <dd className="tabular">
              <Hours value={end} />
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
