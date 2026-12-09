// The pixel field: a still grid of 2 px square dots behind the
// page, fading out towards the edges from the point `at`. Texture, not a picture.
const TILE =
  "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='22' height='22' shape-rendering='crispEdges'%3E%3Crect width='2' height='2' fill='%23fff' fill-opacity='0.13'/%3E%3C/svg%3E\")"

export function PixelField({ at = '50% 40%', fixed = true }: { at?: string; fixed?: boolean }) {
  const mask = `radial-gradient(ellipse 70% 65% at ${at}, #000 30%, transparent 100%)`
  return (
    <div
      aria-hidden
      className={`pointer-events-none inset-0 -z-10 ${fixed ? 'fixed' : 'absolute'}`}
      style={{ backgroundImage: TILE, maskImage: mask, WebkitMaskImage: mask }}
    />
  )
}
