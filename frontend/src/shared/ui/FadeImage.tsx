import { useState } from 'react'
import './fadeImage.css'

type Layer = { src: string; id: number }

// A picture whose source changes in place. The old one stays until the new one is loaded, then the
// new one fades in over it, so the frame never flashes empty. Fills its positioned parent.
export function FadeImage({ src, onError }: { src: string; onError?: () => void }) {
  // Each change gets a new element: one already loaded would never say so again.
  const [state, setState] = useState<{ front: Layer; ready: boolean; back?: Layer }>({
    front: { src, id: 0 },
    ready: false,
  })
  if (state.front.src !== src) {
    // A picture skipped before it loaded was never seen: the one under it stays.
    const back = state.ready ? state.front : state.back
    setState(
      back?.src === src ? { front: back, ready: true } : { front: { src, id: state.front.id + 1 }, ready: false, back },
    )
  }
  const { front, ready, back } = state
  const settle = (patch: { ready: boolean } | { back: undefined }) =>
    setState((now) => (now.front.id === front.id ? { ...now, ...patch } : now))
  return (
    <span className="fade-image">
      {back && <img key={back.id} src={back.src} alt="" draggable={false} data-ready />}
      <img
        key={front.id}
        src={front.src}
        alt=""
        draggable={false}
        data-ready={ready || undefined}
        onLoad={() => settle({ ready: true })}
        onError={() => {
          settle({ ready: true })
          onError?.()
        }}
        onTransitionEnd={(e) => e.propertyName === 'opacity' && ready && settle({ back: undefined })}
      />
    </span>
  )
}
