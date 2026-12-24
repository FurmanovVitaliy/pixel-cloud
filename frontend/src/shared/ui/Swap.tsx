import { useState, type ReactNode } from 'react'
import './swap.css'

type Layer = { id: string; node: ReactNode }

// Content that changes (the game's on Home) while the frame around it stands still. The old content starts
// to leave at once, whether or not the next is ready (id is undefined until then), and the two pass
// each other in one place: the parent is a .swaps, or a grid of one cell.
export function Swap({
  id,
  as: Tag = 'div',
  className = 'swap',
  children,
}: {
  id: string | undefined
  as?: 'div' | 'span'
  className?: string
  children: ReactNode
}) {
  const next = id === undefined ? undefined : { id, node: children }
  const [{ front, back }, setSeen] = useState<{ front?: Layer; back?: Layer }>({ front: next })
  if (front?.id !== id) setSeen({ front: next, back: front ?? back })
  // Kept as last drawn, for when it is this one's turn to leave.
  else if (front && front.node !== children) setSeen({ front: next, back })
  return (
    <>
      {back && back.id !== front?.id && (
        <Tag
          key={back.id}
          className={className}
          data-leaving
          inert
          onAnimationEnd={(event) => event.target === event.currentTarget && setSeen((now) => ({ front: now.front }))}
        >
          {back.node}
        </Tag>
      )}
      {front && (
        <Tag key={front.id} className={className}>
          {front.node}
        </Tag>
      )}
    </>
  )
}
