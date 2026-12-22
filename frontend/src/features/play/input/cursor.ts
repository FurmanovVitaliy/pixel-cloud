// The game's cursor: gamescope leaves it out of the picture, so the station says
// where it is on the game's screen and whether the game shows it, and the page draws its own cursor
// there. It comes on the pad channel, the last one wins.

export interface CursorMessage {
  type: 'cursor'
  x: number
  y: number
  // The window gamescope shows, which it fits into the picture whole (a sign-in window smaller
  // than the screen fills the picture too).
  w: number
  h: number
  shown: boolean
}

export function parseCursor(data: unknown): CursorMessage | null {
  if (typeof data !== 'string' || !data.includes('"cursor"')) return null
  try {
    const msg = JSON.parse(data) as Partial<CursorMessage>
    const { x, y, w, h } = msg
    if (
      msg.type !== 'cursor' ||
      typeof x !== 'number' ||
      typeof y !== 'number' ||
      typeof w !== 'number' ||
      typeof h !== 'number'
    )
      return null
    if (!(w > 0 && h > 0)) return null
    return { type: 'cursor', x, y, w, h, shown: msg.shown === true }
  } catch {
    return null
  }
}

interface Size {
  width: number
  height: number
}

// fit is the rectangle of inner shown whole and centred in outer, as object-fit: contain and gamescope
// both do.
function fit(inner: Size, outer: Size) {
  const scale = Math.min(outer.width / inner.width, outer.height / inner.height)
  const width = inner.width * scale
  const height = inner.height * scale
  return { left: (outer.width - width) / 2, top: (outer.height - height) / 2, width, height }
}

// cursorPlace is where the cursor's tip is in the video element of size box, whose picture of size
// picture is shown whole (object-fit: contain) and holds the game's window whole in turn; null before
// the picture's size is known.
export function cursorPlace(msg: CursorMessage, box: Size, picture: Size): { left: number; top: number } | null {
  if (!(picture.width > 0 && picture.height > 0 && box.width > 0 && box.height > 0)) return null
  const shown = fit(picture, box)
  const win = fit({ width: msg.w, height: msg.h }, shown)
  return {
    left: shown.left + win.left + (msg.x / msg.w) * win.width,
    top: shown.top + win.top + (msg.y / msg.h) * win.height,
  }
}
