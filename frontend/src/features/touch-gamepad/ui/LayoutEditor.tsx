import { ChevronDown, ChevronUp, EyeOff, Plus } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { Button, CheckRow, Segmented } from '@/shared/ui'
import { SAFE_BOX, useBox } from '../lib/box'
import { finished, freeBand, moveTo, overlapping, rename, resetTo, scaleTo, setHidden, setLook } from '../model/edit'
import {
  CONTROLS,
  CONTROL_IDS,
  geometry,
  MAX_NAME,
  OPACITY_MIN,
  orientationOf,
  PRESET_IDS,
  preset,
  SCALE_MAX,
  SCALE_MIN,
  unitOf,
  type ControlId,
  type TouchProfile,
} from '../lib/layout'
import { ControlView } from './TouchGamepad'

type Drag = { id: ControlId; pointer: number; ox: number; oy: number }
type Pinch = { id: ControlId; from: number; scale: number }

// LayoutEditor: the player places the touch gamepad's controls over the game. A control follows
// the finger that drags it and a second finger pinches it larger or smaller; the panel picks the
// layout, its name, look and preset. The screen held upright and on its side keep places of their
// own: the editor moves the ones of the way it is held. Nothing is kept until Save.
export function LayoutEditor({
  profile,
  onSave,
  onCancel,
}: {
  profile: TouchProfile
  onSave: (profile: TouchProfile) => void
  onCancel: () => void
}) {
  const [draft, setDraft] = useState(profile)
  const [selected, setSelected] = useState<ControlId | null>(null)
  const [folded, setFolded] = useState(false)
  const [dragging, setDragging] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const box = useBox(root)
  const layout = draft.layouts[draft.active]!
  const geoms = useMemo(() => (box.w && box.h ? geometry(layout, box.w, box.h) : []), [layout, box.w, box.h])
  const crowded = useMemo(() => overlapping(geoms), [geoms])
  const hidden = CONTROL_IDS.filter((id) => layout.controls[id].hidden)
  const unit = box.w && box.h ? unitOf(box.w, box.h) : 4

  // The fingers on the canvas, by pointer id, for the pinch.
  const [fingers] = useState(() => new Map<number, { x: number; y: number }>())
  const drag = useRef<Drag | null>(null)
  const pinch = useRef<Pinch | null>(null)

  // Esc leaves without keeping, as the other panels over the game do.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onCancel()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onCancel])

  const local = (e: React.PointerEvent) => {
    const r = root.current!.getBoundingClientRect()
    return { x: e.clientX - r.left, y: e.clientY - r.top }
  }
  const spread = () => {
    const [a, b] = [...fingers.values()]
    return a && b ? Math.hypot(a.x - b.x, a.y - b.y) : 0
  }
  const startPinch = () => {
    const id = drag.current?.id ?? selected
    if (fingers.size === 2 && id) pinch.current = { id, from: spread(), scale: layout.controls[id].scale }
  }
  const lift = (e: React.PointerEvent) => {
    fingers.delete(e.pointerId)
    if (drag.current?.pointer === e.pointerId) drag.current = null
    if (fingers.size < 2) pinch.current = null
    if (fingers.size === 0) setDragging(false)
  }

  const orientation = box.w && box.h ? orientationOf(box.w, box.h) : 'land'
  const band = useMemo(() => freeBand(geoms, box.w, box.h), [geoms, box.w, box.h])

  return (
    <div
      role="dialog"
      aria-modal
      aria-label="Edit the touch gamepad"
      className="absolute inset-0 z-20 touch-none bg-black/55 select-none [-webkit-touch-callout:none]"
      onContextMenu={(e) => e.preventDefault()}
    >
      <div
        ref={root}
        className={SAFE_BOX}
        // A faint grid of 8 units: what the controls line up by.
        style={{
          backgroundImage:
            'linear-gradient(rgba(255,255,255,0.05) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.05) 1px, transparent 1px)',
          backgroundSize: `${unit * 8}px ${unit * 8}px`,
          ...({ '--rest': layout.opacity } as CSSProperties),
        }}
        onPointerDown={(e) => {
          fingers.set(e.pointerId, local(e))
          if (fingers.size === 2) startPinch()
          else if (e.target === e.currentTarget) setSelected(null)
        }}
        onPointerMove={(e) => {
          if (!fingers.has(e.pointerId)) return
          const at = local(e)
          fingers.set(e.pointerId, at)
          const p = pinch.current
          if (p) {
            const s = spread()
            if (p.from > 0) setDraft((d) => scaleTo(d, p.id, (p.scale * s) / p.from))
            return
          }
          const d = drag.current
          if (d?.pointer === e.pointerId) setDraft((v) => moveTo(v, d.id, at.x - d.ox, at.y - d.oy, box.w, box.h))
        }}
        onPointerUp={lift}
        onPointerCancel={lift}
      >
        {geoms.map((g) => (
          <div
            key={g.id}
            onPointerDown={(e) => {
              const at = local(e)
              e.currentTarget.parentElement?.setPointerCapture(e.pointerId)
              if (fingers.size === 0) {
                drag.current = { id: g.id, pointer: e.pointerId, ox: at.x - g.cx, oy: at.y - g.cy }
                setSelected(g.id)
                setDragging(true)
              }
            }}
          >
            <ControlView
              geom={g}
              icons={layout.icons}
              className={`cursor-grab rounded-full outline-2 outline-offset-4 ${
                selected === g.id ? 'outline-ember' : crowded.has(g.id) ? 'outline-danger' : 'outline-transparent'
              }`}
            />
          </div>
        ))}

        <div className="pointer-events-none absolute inset-x-0 top-2 flex justify-center px-4">
          <div className="pointer-events-auto flex items-center gap-2 rounded-[12px] bg-ground/90 p-1.5 backdrop-blur-md">
            <Button variant="quiet" onClick={onCancel}>
              Cancel
            </Button>
            <span className="px-1 text-[13px] text-muted max-sm:hidden">
              {orientation === 'port' ? 'Portrait' : 'Landscape'}
            </span>
            <Button className="tap-44 h-9! px-4! text-[13px]!" onClick={() => onSave(finished(draft))}>
              Save
            </Button>
          </div>
        </div>

        <div
          style={{ top: band.top }}
          className={`absolute left-1/2 w-[min(360px,calc(100%-32px))] -translate-x-1/2 rounded-[14px] bg-ground/92 text-ink shadow-[0_12px_40px_-12px_rgba(0,0,0,0.8)] backdrop-blur-md transition-opacity duration-(--dur-2) ${
            dragging ? 'pointer-events-none opacity-0' : 'opacity-100'
          }`}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <button
            type="button"
            onClick={() => setFolded((v) => !v)}
            aria-expanded={!folded}
            className="flex w-full items-center justify-between px-4 py-2.5 text-[13px] font-semibold"
          >
            {selected ? CONTROLS[selected].label : 'Layout'}
            {folded ? <ChevronDown className="size-4" aria-hidden /> : <ChevronUp className="size-4" aria-hidden />}
          </button>
          {!folded && (
            <div className="space-y-4 overflow-y-auto px-4 pb-4" style={{ maxHeight: band.height }}>
              {selected ? (
                <>
                  <Slider
                    label="Size"
                    value={layout.controls[selected].scale}
                    min={SCALE_MIN}
                    max={SCALE_MAX}
                    onChange={(v) => setDraft((d) => scaleTo(d, selected, v))}
                  />
                  <p className="text-[12px] text-muted">Drag to move. Pinch with a second finger to resize.</p>
                  <div className="flex gap-2">
                    <Button
                      variant="outline"
                      className="h-10! flex-1"
                      onClick={() => {
                        setDraft((d) => setHidden(d, selected, true))
                        setSelected(null)
                      }}
                    >
                      <EyeOff className="size-4" aria-hidden /> Hide
                    </Button>
                    <Button variant="outline" className="h-10! flex-1" onClick={() => setSelected(null)}>
                      Done
                    </Button>
                  </div>
                </>
              ) : (
                <>
                  <Segmented
                    label="Layout"
                    items={draft.layouts.map((l, i) => ({
                      value: String(i),
                      label: l.name.trim() || `Layout ${i + 1}`,
                    }))}
                    value={String(draft.active)}
                    onPick={(v) => setDraft((d) => ({ ...d, active: Number(v) }))}
                  />
                  <label className="block text-[12px] text-muted">
                    Name
                    <input
                      value={layout.name}
                      maxLength={MAX_NAME}
                      onChange={(e) => setDraft((d) => rename(d, d.active, e.target.value))}
                      className="mt-1 block h-10 w-full rounded-[8px] border border-line bg-surface px-3 text-[15px] text-ink"
                    />
                  </label>
                  <Slider
                    label="Opacity"
                    value={layout.opacity}
                    min={OPACITY_MIN}
                    max={1}
                    onChange={(v) => setDraft((d) => setLook(d, { opacity: v }))}
                  />
                  <Segmented
                    label="Icons"
                    items={[
                      { value: 'clean', label: 'Clean' },
                      { value: 'pixel', label: 'Pixel' },
                    ]}
                    value={layout.icons}
                    onPick={(icons) => setDraft((d) => setLook(d, { icons }))}
                  />
                  <Segmented
                    label="Sticks"
                    items={[
                      { value: 'floating', label: 'Floating stick' },
                      { value: 'fixed', label: 'Fixed stick' },
                    ]}
                    value={layout.stick}
                    onPick={(stick) => setDraft((d) => setLook(d, { stick }))}
                  />
                  <CheckRow on={draft.haptics} onToggle={() => setDraft((d) => ({ ...d, haptics: !d.haptics }))}>
                    Vibrate on press and with the game
                  </CheckRow>
                  {hidden.length > 0 && (
                    <div>
                      <p className="mb-2 text-[12px] text-muted">Hidden</p>
                      <div className="flex flex-wrap gap-2">
                        {hidden.map((id) => (
                          <button
                            key={id}
                            type="button"
                            onClick={() => setDraft((d) => setHidden(d, id, false))}
                            className="press inline-flex h-9 items-center gap-1 rounded-full border border-line px-3 text-[13px] text-ink/85 hover:bg-surface"
                          >
                            <Plus className="size-3.5" aria-hidden /> {CONTROLS[id].label}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}
                  <div>
                    <p className="mb-2 text-[12px] text-muted">Start over from</p>
                    <div className="grid grid-cols-3 gap-2">
                      {PRESET_IDS.map((id) => (
                        <Button
                          key={id}
                          variant="outline"
                          className="h-10! px-2!"
                          onClick={() => setDraft((d) => resetTo(d, id))}
                        >
                          {preset(id).name}
                        </Button>
                      ))}
                    </div>
                  </div>
                </>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function Slider({
  label,
  value,
  min,
  max,
  onChange,
}: {
  label: string
  value: number
  min: number
  max: number
  onChange: (v: number) => void
}) {
  return (
    <label className="block text-[12px] text-muted">
      <span className="flex justify-between">
        {label}
        <span className="tabular text-ink/85">{Math.round(value * 100)}%</span>
      </span>
      <input
        type="range"
        min={min}
        max={max}
        step={0.05}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="mt-2 block h-6 w-full accent-ink"
      />
    </label>
  )
}
