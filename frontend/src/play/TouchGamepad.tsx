import { useEffect, useRef, type CSSProperties, type PointerEvent } from 'react'
import { dpadAt, faceAt, moveTouchStick, pressTouch, releaseTouchPad, setTouchPad } from './touchPad'

// Buttons of the Standard Gamepad layout.
const A = 0
const B = 1
const X = 2
const Y = 3
const LB = 4
const RB = 5
const LT = 6
const RT = 7
const BACK = 8
const START = 9
const UP = 12
const DOWN = 13
const LEFT = 14
const RIGHT = 15

// A finger this far from a stick's centre is its full tilt; the knob stops at the rim.
const STICK_REACH = 0.42
// A short buzz on a press where the phone can (Android); iPhones have no vibration for the web.
const BUZZ_MS = 8

// TouchGamepad: the gamepad drawn over the game for a touch screen without a real pad. The left
// thumb has the left stick with the d-pad over it, the right thumb A B X Y with the right stick
// under them; the shoulders and triggers stand at the top corners, Back and Start at the foot.
// Every control follows its own finger, so two thumbs (and a finger on a shoulder) play at once.
// The presses go to the on-screen pad (touchPad.ts), which the pad loop sends as a real one. A
// touch here is the game's: it does not wake the stream's controls, which a touch elsewhere does.
export function TouchGamepad() {
  useEffect(() => {
    setTouchPad(true)
    // A hidden tab or a call over the game: nothing stays held.
    const release = () => releaseTouchPad()
    const hidden = () => document.hidden && release()
    document.addEventListener('visibilitychange', hidden)
    window.addEventListener('blur', release)
    return () => {
      setTouchPad(false)
      document.removeEventListener('visibilitychange', hidden)
      window.removeEventListener('blur', release)
    }
  }, [])

  return (
    <div
      aria-hidden
      data-touch-gamepad
      onContextMenu={(e) => e.preventDefault()}
      className="pointer-events-none absolute inset-0 z-10 select-none [--btn:clamp(44px,12vmin,64px)] [--cell:clamp(36px,10vmin,52px)] [--stick:clamp(108px,30vmin,172px)] [-webkit-touch-callout:none]"
    >
      {/* Shoulders and triggers: the trigger outside, as on the pad's top edge. */}
      <div className="absolute top-16 left-4 flex gap-2">
        <Key button={LT} label="LT" wide />
        <Key button={LB} label="LB" wide />
      </div>
      <div className="absolute top-16 right-4 flex gap-2">
        <Key button={RB} label="RB" wide />
        <Key button={RT} label="RT" wide />
      </div>

      {/* Left thumb: the d-pad, and the stick under it where the thumb rests. */}
      <div className="absolute bottom-[calc(var(--stick)+28px)] left-5">
        <Cluster
          size="calc(var(--cell) * 3)"
          pick={dpadAt}
          keys={[
            { button: UP, label: '▲', at: [1, 0] },
            { button: LEFT, label: '◀', at: [0, 1] },
            { button: RIGHT, label: '▶', at: [2, 1] },
            { button: DOWN, label: '▼', at: [1, 2] },
          ]}
          cell="var(--cell)"
          square
        />
      </div>
      <div className="absolute bottom-4 left-[calc(var(--cell)+16px)]">
        <Stick stick={0} />
      </div>

      {/* Right thumb: A B X Y as on the pad, and the stick under them. */}
      <div className="absolute right-5 bottom-[calc(var(--stick)+20px)]">
        <Cluster
          size="calc(var(--btn) * 3)"
          pick={faceAt}
          keys={[
            { button: Y, label: 'Y', at: [1, 0] },
            { button: X, label: 'X', at: [0, 1] },
            { button: B, label: 'B', at: [2, 1] },
            { button: A, label: 'A', at: [1, 2] },
          ]}
          cell="var(--btn)"
        />
      </div>
      <div className="absolute right-[calc(var(--btn)+16px)] bottom-4">
        <Stick stick={1} />
      </div>

      {/* Back and Start at the foot, between the thumbs; both at once are Home (Steam's menu). Held
          upright, the sticks meet in the middle: the two stand one over the other between the d-pad and A B X Y. */}
      <div className="absolute bottom-4 left-1/2 flex -translate-x-1/2 gap-3 portrait:bottom-[calc(var(--stick)+44px)] portrait:flex-col portrait:items-center portrait:gap-2">
        <Key button={BACK} label="Back" small />
        <Key button={START} label="Start" small />
      </div>
    </div>
  )
}

// The look of a control at rest and pressed (data-on): dim enough to see the game through it.
const FACE =
  'grid place-items-center bg-black/40 font-sans font-bold text-ink/85 ring-1 ring-white/30 transition-[background-color,color,transform] duration-(--dur-1) data-on:scale-95 data-on:bg-ink/85 data-on:text-ground motion-reduce:transition-none'

function buzz() {
  navigator.vibrate?.(BUZZ_MS)
}

// Key: one button for one finger.
function Key({ button, label, wide, small }: { button: number; label: string; wide?: boolean; small?: boolean }) {
  const set = (e: PointerEvent<HTMLDivElement>, down: boolean) => {
    e.stopPropagation()
    if (down) {
      e.currentTarget.setPointerCapture(e.pointerId)
      buzz()
    }
    e.currentTarget.toggleAttribute('data-on', down)
    pressTouch(button, down)
  }
  return (
    <div
      onPointerDown={(e) => set(e, true)}
      onPointerUp={(e) => set(e, false)}
      onPointerCancel={(e) => set(e, false)}
      className={`${FACE} pointer-events-auto touch-none ${
        small
          ? 'h-9 rounded-full px-4 text-[12px] tracking-[0.04em] uppercase portrait:px-2.5 portrait:text-[11px]'
          : wide
            ? 'h-11 w-16 rounded-full text-[14px]'
            : 'size-(--btn) rounded-full'
      }`}
    >
      {label}
    </div>
  )
}

type ClusterKey = { button: number; label: string; at: [number, number] }

// Cluster: four buttons under one surface. A finger may slide from one to the next without lifting,
// as a thumb does on a pad; pick tells which buttons a point (0…1 across the cluster) holds.
function Cluster({
  keys,
  size,
  cell,
  pick,
  square,
}: {
  keys: ClusterKey[]
  size: string
  cell: string
  pick: (x: number, y: number) => number[]
  square?: boolean
}) {
  const box = useRef<HTMLDivElement>(null)
  // What each finger on the cluster holds.
  const fingers = useRef(new Map<number, number[]>())

  const apply = () => {
    const held = new Set([...fingers.current.values()].flat())
    for (const k of keys) {
      const on = held.has(k.button)
      const el = box.current?.querySelector(`[data-button="${k.button}"]`)
      if (on && !el?.hasAttribute('data-on')) buzz()
      el?.toggleAttribute('data-on', on)
      pressTouch(k.button, on)
    }
  }
  const at = (e: PointerEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    fingers.current.set(e.pointerId, pick((e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height))
    apply()
  }
  const lift = (e: PointerEvent<HTMLDivElement>) => {
    e.stopPropagation()
    fingers.current.delete(e.pointerId)
    apply()
  }

  return (
    <div
      ref={box}
      onPointerDown={(e) => {
        e.stopPropagation()
        e.currentTarget.setPointerCapture(e.pointerId)
        at(e)
      }}
      onPointerMove={(e) => fingers.current.has(e.pointerId) && at(e)}
      onPointerUp={lift}
      onPointerCancel={lift}
      className="pointer-events-auto relative touch-none"
      style={{ width: size, height: size }}
    >
      {keys.map((k) => (
        <span
          key={k.button}
          data-button={k.button}
          className={`${FACE} absolute ${square ? 'rounded-[10px] text-[13px]' : 'rounded-full text-[17px]'}`}
          style={
            {
              width: cell,
              height: cell,
              left: `calc(${cell} * ${k.at[0]})`,
              top: `calc(${cell} * ${k.at[1]})`,
            } as CSSProperties
          }
        >
          {k.label}
        </span>
      ))}
    </div>
  )
}

// Stick: a ring with a knob that follows the thumb and springs back when it lifts. The knob moves
// by a transform written straight on it: no React render on every move.
function Stick({ stick }: { stick: 0 | 1 }) {
  const knob = useRef<HTMLSpanElement>(null)
  const finger = useRef<{ id: number; cx: number; cy: number; r: number } | null>(null)

  const place = (x: number, y: number, travel: string) => {
    const k = knob.current
    const f = finger.current
    if (!k) return
    const r = f?.r ?? 0
    k.style.transition = travel
    k.style.transform = `translate3d(${x * r}px, ${y * r}px, 0)`
    moveTouchStick(stick, x, y)
  }
  const follow = (e: PointerEvent<HTMLDivElement>) => {
    const f = finger.current
    if (!f || f.id !== e.pointerId) return
    let x = (e.clientX - f.cx) / f.r
    let y = (e.clientY - f.cy) / f.r
    const m = Math.hypot(x, y)
    if (m > 1) {
      x /= m
      y /= m
    }
    place(x, y, 'none')
  }
  const lift = (e: PointerEvent<HTMLDivElement>) => {
    e.stopPropagation()
    if (finger.current?.id !== e.pointerId) return
    place(0, 0, 'transform var(--dur-1) var(--ease-out-expo)')
    finger.current = null
    e.currentTarget.removeAttribute('data-on')
  }

  return (
    <div
      onPointerDown={(e) => {
        e.stopPropagation()
        if (finger.current) return
        e.currentTarget.setPointerCapture(e.pointerId)
        const r = e.currentTarget.getBoundingClientRect()
        finger.current = {
          id: e.pointerId,
          cx: r.left + r.width / 2,
          cy: r.top + r.height / 2,
          r: r.width * STICK_REACH,
        }
        e.currentTarget.setAttribute('data-on', '')
        follow(e)
      }}
      onPointerMove={follow}
      onPointerUp={lift}
      onPointerCancel={lift}
      className="group pointer-events-auto grid size-(--stick) touch-none place-items-center rounded-full bg-black/30 ring-1 ring-white/25 transition-[background-color] duration-(--dur-1) data-on:bg-black/45"
    >
      <span
        ref={knob}
        className="block size-[42%] rounded-full bg-ink/35 ring-1 ring-white/50 transition-[background-color] group-data-on:bg-ink/70"
      />
    </div>
  )
}
