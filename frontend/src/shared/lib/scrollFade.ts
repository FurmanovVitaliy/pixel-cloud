import type { UIEvent } from 'react'

// The head fade of a scroll area (scroll-fade-head in app/styles/layout.css) reads how far it has moved: solid
// at rest, it dissolves over its reach once the area scrolls. As a capture handler on a page it
// serves every scroll area inside.
export function trackScrollTop(e: UIEvent<HTMLElement>) {
  const el = e.target
  if (el instanceof HTMLElement) el.style.setProperty('--scroll-top', `${el.scrollTop}px`)
}
