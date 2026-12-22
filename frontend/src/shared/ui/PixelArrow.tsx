const step = 'M0 0h2v1h1v1h1v1H3v1H2v1H0V4h1V3h1V2H1V1H0Z'

// PixelCloud's stepped chevron on an 8x5 (forward) or 4x5 (back) integer grid.
// compact scales the forward chevron cleanly by 2x (16x10) for navigation controls.
export function PixelArrow({ back = false, compact = false }: { back?: boolean; compact?: boolean }) {
  return (
    <svg
      aria-hidden
      viewBox={back ? '0 0 4 5' : '0 0 8 5'}
      width={back ? 8 : compact ? 16 : 24}
      height={back ? 10 : compact ? 10 : 15}
      fill="currentColor"
      shapeRendering="crispEdges"
    >
      <path d={step} transform={back ? 'translate(4 0) scale(-1 1)' : undefined} />
      {!back && <path d={step} transform="translate(4 0)" />}
    </svg>
  )
}
