import { useEffect, useState } from 'react'
import { commandFor } from './bindings'
import { typable } from './keyboard'
import { current, openWindow } from './page'
import { PadHint } from './PadHint'

const order = ['a', 'x', 'y', 'lb', 'lt', 'r3', 'start', 'b'] as const
type Command = { key: (typeof order)[number]; label: string }

function action(el: HTMLElement | null) {
  if (!el || el.closest('[data-pad-skip], [inert], [aria-hidden=true]') || el.matches(':disabled')) return
  if (el.closest('[aria-modal=true]')?.querySelector('[data-pad-scope]') && !el.closest('[data-pad-scope]')) return
  const label = el.closest<HTMLElement>('[data-pad-action]')?.dataset.padAction
  if (label !== undefined) return label
  if (typable(el)) return 'Type'
  if (el.matches('[role=switch], [role=checkbox], [type=checkbox], [aria-pressed], summary')) return 'Toggle'
  if (el.matches('a, [aria-haspopup]')) return 'Open'
  if (el.matches('button')) return 'Select'
}

function read(): Command[] {
  const root = document.documentElement
  if (root.dataset.input !== 'gamepad' || root.hasAttribute('data-pad-suspended')) return []
  const modal = openWindow()
  if (modal?.hasAttribute('data-pad-keyboard')) return []
  const el = current()
  const back = modal ? (modal.dataset.padBack ?? 'Close') : undefined
  return order.flatMap((key) => {
    const fallback = key === 'a' ? action(el) : key === 'b' ? back : undefined
    const label = commandFor(key, fallback, modal)
    return label ? [{ key, label }] : []
  })
}

// Update on changes to the bindings or focus, never on every read of the controller.
export function PadCommands() {
  const [commands, setCommands] = useState<Command[]>([])
  useEffect(() => {
    let frame = 0
    const schedule = () => {
      if (frame) return
      frame = requestAnimationFrame(() => {
        frame = 0
        setCommands(read())
      })
    }
    const observer = new MutationObserver(schedule)
    observer.observe(document.documentElement, {
      attributes: true,
      subtree: true,
      attributeFilter: [
        'data-input',
        'data-pad-suspended',
        'data-pad-back',
        'data-pad-action',
        'aria-modal',
        'disabled',
      ],
    })
    document.addEventListener('pad:focus', schedule)
    document.addEventListener('pad:commands', schedule)
    schedule()
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
      document.removeEventListener('pad:focus', schedule)
      document.removeEventListener('pad:commands', schedule)
    }
  }, [])
  if (!commands.length) return null
  return (
    <div className="pad-commands" aria-hidden>
      {commands.map(({ key, label }) => (
        <span key={key}>
          <PadHint label={key.toUpperCase()} />
          {key === 'lb' && <PadHint label="RB" />}
          {key === 'lt' && <PadHint label="RT" />}
          {label}
        </span>
      ))}
    </div>
  )
}
