// A wait told in the mark's own pixels: three squares lighting up in turn, after the label of a
// busy action. Still under reduced motion (pixel-wait, app/styles/utilities.css).
export function PixelDots() {
  return (
    <span aria-hidden className="inline-flex gap-[3px]">
      {[0, 1, 2].map((i) => (
        <span key={i} className="pixel-wait size-[5px] bg-current" style={{ animationDelay: `${i * 140}ms` }} />
      ))}
    </span>
  )
}
