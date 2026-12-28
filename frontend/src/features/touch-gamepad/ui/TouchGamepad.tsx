import { useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { SAFE_BOX, useBox } from '../lib/box'
import { TouchEngine } from '../model/engine'
import { tick } from '@/shared/pad/feel'
import { Glyph } from './icons'
import { BTN, geometry, type ControlId, type Geom, type IconStyle, type Layout } from '../lib/layout'
import { moveTouchStick, pressTouch, releaseTouchPad, setTouchPad } from '@/shared/pad/touchPad'
import { baseStyle, type PixelBase } from './pixel/sprites'

// TouchGamepad: the gamepad drawn over the game for a touch screen without a real pad, as the
// player's layout places it. The engine (engine.ts) tells which control each finger holds; the
// presses go to the on-screen pad (shared/pad/touchPad.ts), which the pad loop sends as a real one. A press
// shows by an attribute written straight on its element, not by a React render. A touch here is
// the game's: it does not wake the stream's controls, which a touch elsewhere does.
export function TouchGamepad({ layout }: { layout: Layout }) {
  const root = useRef<HTMLDivElement>(null)
  const box = useBox(root)
  const geoms = useMemo(() => (box.w && box.h ? geometry(layout, box.w, box.h) : []), [layout, box.w, box.h])
  const [views] = useState(() => new Map<ControlId, HTMLElement>())
  const [origin] = useState(() => ({ x: 0, y: 0 }))

  const [engine] = useState(
    () =>
      new TouchEngine({
        press: (button, down) => pressTouch(button, down),
        stick: (stick, x, y) => moveTouchStick(stick, x, y),
        showHeld: (id, held) => {
          const el = views.get(id)
          if (!el) return
          const parts = el.querySelectorAll<HTMLElement>('[data-button]')
          if (parts.length === 0) el.toggleAttribute('data-on', held.length > 0)
          parts.forEach((p) => p.toggleAttribute('data-on', held.includes(Number(p.dataset.button))))
        },
        showStick: (id, ring, knob, active) => {
          const el = views.get(id)
          const ringEl = el?.querySelector<HTMLElement>('[data-ring]')
          const knobEl = el?.querySelector<HTMLElement>('[data-knob]')
          if (!el || !ringEl || !knobEl) return
          el.toggleAttribute('data-on', active)
          // Held, the stick follows the thumb at once; let go, it springs back.
          const travel = active ? 'none' : 'transform var(--dur-2) var(--ease-out-expo)'
          ringEl.style.transition = travel
          knobEl.style.transition = travel
          ringEl.style.transform = `translate3d(${ring[0]}px, ${ring[1]}px, 0)`
          knobEl.style.transform = `translate3d(${knob[0]}px, ${knob[1]}px, 0)`
        },
        buzz: tick,
      }),
  )

  useEffect(() => {
    engine.setMode(layout.stick)
    engine.setGeometry(geoms)
  }, [engine, geoms, layout.stick])

  useEffect(() => {
    setTouchPad(true)
    // A hidden tab or a call over the game: nothing stays held.
    const release = () => {
      engine.releaseAll()
      releaseTouchPad()
    }
    const hidden = () => document.hidden && release()
    document.addEventListener('visibilitychange', hidden)
    window.addEventListener('blur', release)
    return () => {
      engine.releaseAll()
      setTouchPad(false)
      document.removeEventListener('visibilitychange', hidden)
      window.removeEventListener('blur', release)
    }
  }, [engine])

  const point = (e: React.PointerEvent) => [e.clientX - origin.x, e.clientY - origin.y] as const

  return (
    <div
      aria-hidden
      data-touch-gamepad
      onContextMenu={(e) => e.preventDefault()}
      className="pointer-events-none absolute inset-0 z-10 select-none [-webkit-touch-callout:none]"
      style={{ '--rest': layout.opacity } as CSSProperties}
    >
      <div ref={root} className={SAFE_BOX}>
        {geoms.map((g) => (
          <ControlView
            key={g.id}
            geom={g}
            icons={layout.icons}
            ref={(el) => {
              if (el) views.set(g.id, el)
              else views.delete(g.id)
            }}
          />
        ))}
        {/* The touch areas, a little beyond each control: the engine picks the control a finger
            meant, whichever area it landed on. */}
        {geoms.map((g) => (
          <div
            key={g.id}
            className="pointer-events-auto absolute touch-none rounded-full"
            style={{ left: g.cx - g.w * 0.65, top: g.cy - g.h * 0.65, width: g.w * 1.3, height: g.h * 1.3 }}
            onPointerDown={(e) => {
              e.stopPropagation()
              const r = root.current?.getBoundingClientRect()
              origin.x = r?.left ?? 0
              origin.y = r?.top ?? 0
              const [x, y] = point(e)
              if (engine.down(e.pointerId, x, y)) e.currentTarget.setPointerCapture(e.pointerId)
            }}
            onPointerMove={(e) => {
              const [x, y] = point(e)
              engine.move(e.pointerId, x, y)
            }}
            onPointerUp={(e) => {
              e.stopPropagation()
              engine.up(e.pointerId)
            }}
            onPointerCancel={(e) => engine.up(e.pointerId)}
          />
        ))}
      </div>
    </div>
  )
}

// The look of a control at rest and pressed (data-on): see-through at rest as the player set it,
// whole and lit while pressed. The press shows at once, the release eases out.
const FACE =
  'grid place-items-center bg-black/45 font-sans font-bold text-ink/90 ring-1 ring-white/35 opacity-(--rest) transition-[background-color,color,transform,opacity,box-shadow] duration-(--dur-1) data-on:scale-90 data-on:bg-ink/90 data-on:text-ground data-on:opacity-100 data-on:shadow-[0_0_0_4px_rgba(255,255,255,0.18)] data-on:duration-0 motion-reduce:transition-none'

const FACE_KEYS: { button: number; at: [number, number] }[] = [
  { button: BTN.Y, at: [1, 0] },
  { button: BTN.X, at: [0, 1] },
  { button: BTN.B, at: [2, 1] },
  { button: BTN.A, at: [1, 2] },
]
const DPAD_KEYS: { button: number; at: [number, number]; round: string }[] = [
  { button: BTN.UP, at: [1, 0], round: 'rounded-t-[30%] rounded-b-[8%]' },
  { button: BTN.LEFT, at: [0, 1], round: 'rounded-l-[30%] rounded-r-[8%]' },
  { button: BTN.RIGHT, at: [2, 1], round: 'rounded-r-[30%] rounded-l-[8%]' },
  { button: BTN.DOWN, at: [1, 2], round: 'rounded-b-[30%] rounded-t-[8%]' },
]

// The Pixel skin's look: the sprite at rest as the player set it, pressed it sinks and lights,
// as an 8-bit button does. The outer element carries data-on, the sprite inside follows it.
const PIXEL =
  'grid place-items-center opacity-(--rest) transition-[filter,transform,opacity] duration-(--dur-1) group-data-on:translate-y-[7%] group-data-on:brightness-[1.8] group-data-on:opacity-100 group-data-on:duration-0 motion-reduce:transition-none'

// PixelKey: one button of the Pixel skin in its box; a wide box keeps the sprite's own shape
// (its pixels stay square) and the box's touch area.
function PixelKey({
  base,
  button,
  box,
  ref,
  part,
  className = '',
}: {
  base: PixelBase
  button: number
  box: CSSProperties
  ref?: React.Ref<HTMLDivElement>
  part?: boolean
  className?: string
}) {
  const h = Number(box.height)
  const w = base === 'pill' ? Math.min(Number(box.width), h * 1.5) : Number(box.width)
  return (
    <div
      ref={ref}
      {...(part ? { 'data-button': button } : {})}
      className={`group absolute grid place-items-center ${className}`}
      style={box}
    >
      <span className={PIXEL} style={{ ...baseStyle(base), width: w, height: h }}>
        <Glyph button={button} style="pixel" />
      </span>
    </div>
  )
}

// ControlView: one control as drawn, positioned by its geometry. The editor draws the same.
export function ControlView({
  geom: g,
  icons,
  ref,
  className = '',
}: {
  geom: Geom
  icons: IconStyle
  ref?: React.Ref<HTMLDivElement>
  className?: string
}) {
  const place: CSSProperties = {
    left: g.cx - g.w / 2,
    top: g.cy - g.h / 2,
    width: g.w,
    height: g.h,
  }
  const pixel = icons === 'pixel'
  if (g.kind === 'stick')
    return (
      <div ref={ref} data-control={g.id} className={`group absolute ${className}`} style={place}>
        <span
          data-ring
          className={
            pixel
              ? 'absolute inset-0 opacity-(--rest) group-data-on:opacity-100'
              : 'absolute inset-0 rounded-full bg-black/30 opacity-(--rest) ring-1 ring-white/30 transition-[background-color,opacity] group-data-on:bg-black/45 group-data-on:opacity-100'
          }
          style={pixel ? baseStyle('ring') : undefined}
        >
          <span
            data-knob
            className={
              pixel
                ? 'absolute inset-[27%] brightness-[1.35] group-data-on:brightness-[2]'
                : 'absolute inset-[29%] rounded-full bg-ink/40 ring-1 ring-white/55 group-data-on:bg-ink/80 group-data-on:ring-white/90'
            }
            style={pixel ? baseStyle('knob') : undefined}
          />
        </span>
      </div>
    )
  if (g.kind === 'face' || g.kind === 'dpad') {
    const cell = g.w / 3
    const keys = g.kind === 'face' ? FACE_KEYS : DPAD_KEYS
    const inset = g.kind === 'face' ? cell * 0.02 : 0
    const size = g.kind === 'face' ? cell * 0.96 : cell
    return (
      <div
        ref={ref}
        data-control={g.id}
        className={`absolute ${className}`}
        style={{ ...place, fontSize: cell * 0.42 } as CSSProperties}
      >
        {g.kind === 'dpad' && pixel && (
          <span
            className="absolute opacity-(--rest)"
            style={{ ...baseStyle('key'), left: cell, top: cell, width: cell, height: cell }}
          />
        )}
        {keys.map((k) => {
          const box = { width: size, height: size, left: cell * k.at[0] + inset, top: cell * k.at[1] + inset }
          return pixel ? (
            <PixelKey key={k.button} part base={g.kind === 'face' ? 'round' : 'key'} button={k.button} box={box} />
          ) : (
            <span
              key={k.button}
              data-button={k.button}
              className={`${FACE} absolute ${'round' in k ? k.round : 'rounded-full'}`}
              style={box}
            >
              <Glyph button={k.button} style={icons} />
            </span>
          )
        })}
        {g.kind === 'dpad' && !pixel && (
          <span
            className="absolute bg-black/45 opacity-(--rest)"
            style={{ left: cell, top: cell, width: cell, height: cell }}
          />
        )}
      </div>
    )
  }
  if (pixel)
    return (
      <PixelKey
        ref={ref}
        base={g.kind === 'round' ? 'round' : 'pill'}
        button={g.input}
        box={place}
        className={className}
      />
    )
  return (
    <div
      ref={ref}
      data-control={g.id}
      className={`${FACE} absolute rounded-full ${className}`}
      style={{ ...place, fontSize: g.h * (g.kind === 'round' ? 0.34 : 0.36) }}
    >
      <Glyph button={g.input} style={icons} />
    </div>
  )
}
