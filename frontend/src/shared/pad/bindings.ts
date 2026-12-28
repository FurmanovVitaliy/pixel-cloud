import { useEffect, useRef, type RefObject } from 'react'
import { openWindow } from './page'
import { isDir, type PadButton, type Press } from './reader'

// Who answers a button of the pad. A part of the page binds the buttons it answers (usePad) and is asked
// while it is on the screen; the one mounted last is asked first. An open window has the pad to itself: only
// what is inside it is asked. A button nobody answers does what it does everywhere (walk.ts).
// edgeLeft and edgeRight: a push that way with nothing more to stand on. ltUp: LT let go.
export type PadHandlers = Partial<Record<PadButton | 'ltUp' | 'edgeLeft' | 'edgeRight', () => void>>

type Labels = Partial<Record<PadButton, string>>
type Options = {
  // Contextual actions in the command bar share the dispatcher's priority and scope.
  hints?: Labels
  focused?: boolean
  // A held button goes on answering.
  hold?: boolean
  // Nobody else is asked while this one is on the screen.
  alone?: boolean
}

type Layer = Options & {
  within: () => Element | null
  handlers: () => PadHandlers | null
  labels: () => Labels | undefined
}

const layers: Layer[] = []

function live({ within, handlers, focused }: Layer, open = openWindow()): boolean {
  const el = within()
  if (!handlers() || !el?.isConnected || el.closest('[inert]')) return false
  if (focused && !el.contains(document.activeElement)) return false
  return !open || open.contains(el)
}

// asked is the layer that answers, or null: `alone` tells that nobody may answer instead.
function asked(name: keyof PadHandlers, open = openWindow()): { layer: Layer | null; alone: boolean } {
  for (let i = layers.length - 1; i >= 0; i--) {
    const layer = layers[i]!
    if (!live(layer, open)) continue
    if (layer.handlers()?.[name]) return { layer, alone: false }
    if (layer.alone) return { layer: null, alone: true }
  }
  return { layer: null, alone: false }
}

export function commandFor(button: PadButton, fallback?: string, open = openWindow()) {
  const { layer, alone } = asked(button, open)
  return layer ? layer.labels()?.[button] : alone ? undefined : fallback
}

function changed() {
  document.dispatchEvent(new Event('pad:commands'))
}

// Who took each held button: its repeats and its release go to the same one and to nobody else, so a
// button that closed a window does not go on in the page under it.
const owners = new Map<PadButton, Layer | 'page' | 'nobody'>()

// answer gives a press to whoever is asked, and to everywhere() when nobody is. It says who took it.
export function answer({ button, phase }: Press, everywhere: (button: PadButton) => void): 'bound' | 'page' | null {
  const owner = owners.get(button)
  if (phase === 'up') {
    owners.delete(button)
    if (button === 'lt' && typeof owner === 'object' && live(owner)) owner.handlers()?.ltUp?.()
    return null
  }
  if (phase === 'again') {
    // Holding A to move from a cover to Play must never press Play.
    if (owner === 'page' && isDir(button)) everywhere(button)
    else if (typeof owner === 'object' && owner.hold && live(owner)) owner.handlers()?.[button]?.()
    else return null
    return owner === 'page' ? 'page' : 'bound'
  }
  const { layer, alone } = asked(button)
  owners.set(button, layer ?? (alone ? 'nobody' : 'page'))
  if (layer) layer.handlers()?.[button]?.()
  else if (!alone) everywhere(button)
  return layer ? 'bound' : alone ? null : 'page'
}

// answerEdge is the same for a push past the last control. It says whether somebody took it.
export function answerEdge(name: 'edgeLeft' | 'edgeRight'): boolean {
  const { layer } = asked(name)
  layer?.handlers()?.[name]?.()
  return !!layer
}

// forget: the pad went to the game or away; what is still held belongs to nobody here.
export function forget() {
  owners.clear()
}

// usePad binds buttons of the pad for as long as the element is on the screen; null binds none.
export function usePad(within: RefObject<Element | null>, handlers: PadHandlers | null, options: Options = {}) {
  const latest = useRef(handlers)
  const labels = useRef(options.hints)
  const { hold, alone, focused } = options
  useEffect(() => {
    latest.current = handlers
    labels.current = options.hints
    changed()
  })
  useEffect(() => {
    const layer: Layer = {
      within: () => within.current,
      handlers: () => latest.current,
      labels: () => labels.current,
      hold,
      alone,
      focused,
    }
    layers.push(layer)
    return () => {
      layers.splice(layers.indexOf(layer), 1)
      changed()
    }
  }, [within, hold, alone, focused])
}
