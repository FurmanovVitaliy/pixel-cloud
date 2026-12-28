import { X } from 'lucide-react'
import type { StreamStatus } from '../model/useStreamRate'
import type { StatsLevel } from '../model/statsLevel'
import { useStreamStatus } from '../model/useStreamStatus'
import { streamFacts, type StreamFacts } from '../rate/facts'
import { diagnosticLines, type InputStatus } from './diagnostics'
import './streamHud.css'

const HEALTH: Record<StreamFacts['health'], string> = {
  good: 'Good connection',
  fair: 'Uneven connection',
  bad: 'Poor connection',
}

// StreamHud is the stream's numbers in the corner of the game, as many as the level asks for. The game
// gets the clicks through it. onClose: while the controls show, the long list has a cross of its own.
export function StreamHud({
  level,
  stream,
  input,
  shortcut,
  onClose,
}: {
  level: StatsLevel
  stream: () => StreamStatus
  input: InputStatus
  shortcut?: string
  onClose?: () => void
}) {
  const status = useStreamStatus(stream, level !== 'off')
  const facts = streamFacts(status.sample, status.shown)
  if (level === 'off') return null
  return (
    <div className="hud tabular" data-level={level}>
      <p className="hud-pill">
        <i data-health={facts?.health} title={facts ? HEALTH[facts.health] : undefined} />
        {!facts ? (
          <span>Measuring</span>
        ) : level === 'compact' ? (
          <span>{[facts.picture, facts.fps, facts.codec].filter(Boolean).join(' · ')}</span>
        ) : (
          <>
            <b>{facts.fps}</b>
            {facts.delay && <span title="From the game to the screen">{facts.delay}</span>}
            {facts.rate && <span>{facts.rate}</span>}
            {facts.path && <span className="hud-more">{facts.path}</span>}
            <span className="hud-more">{[facts.codec, facts.picture].filter(Boolean).join(' ')}</span>
          </>
        )}
        {shortcut && level !== 'compact' && <kbd>{shortcut}</kbd>}
      </p>
      {level === 'diagnostics' && (
        <div className="hud-list">
          <header>
            Diagnostics
            {onClose && (
              <button type="button" aria-label="Close diagnostics" onClick={onClose}>
                <X aria-hidden />
              </button>
            )}
          </header>
          <dl>
            {diagnosticLines(status, input).map(([label, value]) => (
              <div key={label}>
                <dt>{label}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      )}
    </div>
  )
}
