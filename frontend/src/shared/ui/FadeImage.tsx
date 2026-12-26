import { useState, type CSSProperties } from 'react'
import './fadeImage.css'

type Layer = { src: string; id: number; focus?: number }

// A picture whose source changes in place. The old one stays until the new one is loaded, then the
// new one fades in over it, so the frame never flashes empty. Fills its positioned parent. cors: for a
// picture whose pixels are read elsewhere, so that both share one cached answer. focus: --focus of this
// picture alone, for the styles that place it. loaded: the first picture is here already and its place fades
// in by itself, so it is not faded in a second time.
export function FadeImage({
  src,
  cors,
  focus,
  loaded = false,
  onError,
}: {
  src: string
  cors?: boolean
  focus?: number
  loaded?: boolean
  onError?: () => void
}) {
  // Each change gets a new element: one already loaded would never say so again.
  const [state, setState] = useState<{ front: Layer; ready: boolean; back?: Layer }>({
    front: { src, id: 0, focus },
    ready: loaded,
  })
  if (state.front.src !== src) {
    // A picture skipped before it loaded was never seen: the one under it stays.
    const back = state.ready ? state.front : state.back
    setState(
      back?.src === src
        ? { front: back, ready: true }
        : { front: { src, id: state.front.id + 1, focus }, ready: false, back },
    )
  }
  const { front, ready, back } = state
  const crossOrigin = cors ? 'anonymous' : undefined
  const place = (layer: Layer) => ({ '--focus': layer.focus }) as CSSProperties
  const settle = (patch: { ready: boolean } | { back: undefined }) =>
    setState((now) => (now.front.id === front.id ? { ...now, ...patch } : now))
  return (
    <span className="fade-image">
      {back && (
        <img
          key={back.id}
          crossOrigin={crossOrigin}
          src={back.src}
          style={place(back)}
          alt=""
          draggable={false}
          data-ready
        />
      )}
      <img
        key={front.id}
        crossOrigin={crossOrigin}
        src={front.src}
        style={place(front)}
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
