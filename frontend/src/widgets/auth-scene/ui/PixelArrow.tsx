const step = 'M0 0h2v1h1v1h1v1H3v1H2v1H0V4h1V3h1V2H1V1H0Z'

export function PixelArrow({ back = false }: { back?: boolean }) {
  return (
    <svg
      aria-hidden
      viewBox={back ? '0 0 4 5' : '0 0 8 5'}
      width={back ? 8 : 24}
      height={back ? 10 : 15}
      fill="currentColor"
      shapeRendering="crispEdges"
    >
      <path d={step} transform={back ? 'translate(4 0) scale(-1 1)' : undefined} />
      {!back && <path d={step} transform="translate(4 0)" />}
    </svg>
  )
}
