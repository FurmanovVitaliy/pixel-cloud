// A soft edge drawn into a canvas instead of a CSS mask over it. A mask is blended anew in every frame
// in which anything over or under it moves, and one of the whole screen takes a weak device's frame;
// drawn in, it costs nothing until the canvas itself is drawn again.

// An ellipse: its radii as shares of the width and the height, the place of its middle from the top, and
// how much is left of the picture along the radius.
interface Mask {
  x: number
  y: number
  top?: number
  stops: [at: number, alpha: number][]
}

const mask = (x: number, y: number, ...stops: Mask['stops']): Mask => ({ x, y, stops })

const MASKS = {
  // The crosses behind a page's own blocks.
  page: mask(0.84, 0.88, [0.18, 1 / 3], [0.62, 0.8], [1, 0]),
  // Behind a form or a list: weaker under the words.
  form: mask(0.75, 0.85, [0.12, 0.2], [0.58, 2 / 3], [0.98, 0]),
  // Behind one message, a little over the middle.
  state: { ...mask(0.7, 0.74, [0.2, 1], [1, 0]), top: 0.46 },
  // The light of the chosen cover in the library.
  cover: mask(0.58, 0.64, [0.25, 1], [1, 0]),
  // The light of the shown screenshot, wide enough to reach the words.
  shot: mask(0.5, 0.5, [0.22, 1], [0.4, 0.6], [0.62, 0.2], [0.92, 0]),
}
export type MaskName = keyof typeof MASKS

export function applyMask(ctx: CanvasRenderingContext2D, name: MaskName, w: number, h: number) {
  const { x, y, top = 0.5, stops }: Mask = MASKS[name]
  const light = ctx.createRadialGradient(0, 0, 0, 0, 0, 1)
  for (const [at, alpha] of stops) light.addColorStop(at, `rgba(0,0,0,${alpha})`)
  ctx.save()
  ctx.filter = 'none'
  ctx.globalAlpha = 1
  ctx.globalCompositeOperation = 'destination-in'
  ctx.fillStyle = light
  // The gradient is a circle: the canvas is squeezed so that it comes out as the ellipse.
  ctx.translate(w / 2, h * top)
  ctx.scale(w * x, h * y)
  ctx.fillRect(-1 / x, -1 / y, 2 / x, 2 / y)
  ctx.restore()
}
