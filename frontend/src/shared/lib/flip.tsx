import { Component, createRef, type ReactNode } from 'react'
import { reducedMotion } from './reducedMotion'

// A grid that rearranges instead of jumping (the library on My games / All games, a filter, the
// search, the sort): when its key changes, every card in sight travels from where it stood to
// its new place, and the cards that were not there come in from nothing, a few at a time. It is
// the FLIP technique on Web Animations, outside the page's view transitions, so it never waits
// for one or makes one wait. A class, for getSnapshotBeforeUpdate: the one moment React offers
// to read the old places, after the render and before the page changes. A render that keeps the
// key (the catalog asked again) measures nothing.

const MOVE_MS = 420
const ENTER_MS = 320
const EASE = 'cubic-bezier(0.16, 1, 0.3, 1)'
// The longest stagger: past it the rest come in together.
const STAGGER_STEPS = 10
const STAGGER_MS = 18

type Places = Map<string, DOMRect>

function itemsOf(box: HTMLElement | null): HTMLElement[] {
  return Array.from(box?.children ?? []).filter((el): el is HTMLElement => el instanceof HTMLElement)
}

// Where each card stands on the screen now, with any move still under way: a new rearrangement
// starts from what is seen, not from where the last one was going.
function placesOf(box: HTMLElement | null): Places {
  const places: Places = new Map()
  for (const el of itemsOf(box)) if (el.dataset.flip) places.set(el.dataset.flip, el.getBoundingClientRect())
  return places
}

const inSight = (r: DOMRect) => r.bottom > 0 && r.top < window.innerHeight && r.right > 0 && r.left < window.innerWidth

function settle(box: HTMLElement, was: Places) {
  if (was.size === 0 || typeof box.animate !== 'function') return
  if (reducedMotion()) return
  const items = itemsOf(box)
  for (const el of items) for (const a of el.getAnimations()) a.cancel()
  // Every place is read before anything moves: one layout, not one per card.
  const now = items.map((el) => ({ el, from: was.get(el.dataset.flip ?? ''), to: el.getBoundingClientRect() }))
  let entering = 0
  for (const { el, from, to } of now) {
    if (!inSight(to) && !(from && inSight(from))) continue
    if (from) {
      const dx = from.left - to.left
      const dy = from.top - to.top
      if (Math.abs(dx) < 1 && Math.abs(dy) < 1) continue
      el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], {
        duration: MOVE_MS,
        easing: EASE,
      })
    } else {
      el.animate(
        [
          { opacity: 0, transform: 'scale(0.94)' },
          { opacity: 1, transform: 'none' },
        ],
        {
          duration: ENTER_MS,
          easing: EASE,
          delay: Math.min(entering++, STAGGER_STEPS) * STAGGER_MS,
          fill: 'backwards',
        },
      )
    }
  }
}

// FlipList is a <ul> whose children (each marked data-flip with a stable id) rearrange whenever
// flipKey changes.
export class FlipList extends Component<{ flipKey: string; className?: string; children: ReactNode }> {
  private list = createRef<HTMLUListElement>()

  getSnapshotBeforeUpdate(prev: { flipKey: string }): Places | null {
    return prev.flipKey === this.props.flipKey ? null : placesOf(this.list.current)
  }

  componentDidUpdate(_prev: unknown, _state: unknown, was: Places | null) {
    if (was && this.list.current) settle(this.list.current, was)
  }

  render() {
    return (
      <ul ref={this.list} className={this.props.className}>
        {this.props.children}
      </ul>
    )
  }
}
