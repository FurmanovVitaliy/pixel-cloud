import { Check } from 'lucide-react'
import type { CSSProperties } from 'react'
import type { Step } from '../model/sessionView'

// The start of a game on one wire: what is done is lit up to the step that runs, and a light goes on
// from there to the next one.
export function LaunchSteps({ steps, now }: { steps: Step[]; now?: Step }) {
  const at = now ? steps.indexOf(now) : steps.length
  return (
    <ol className="play-steps" style={{ '--n': steps.length } as CSSProperties}>
      {steps.map((step, i) => (
        <li key={step} data-state={i < at ? 'done' : i === at ? 'now' : 'next'} aria-current={i === at || undefined}>
          <i aria-hidden>{i < at && <Check />}</i>
          <b aria-hidden />
          <span>
            {step}
            {i < at && <span className="sr-only"> done</span>}
          </span>
        </li>
      ))}
    </ol>
  )
}
