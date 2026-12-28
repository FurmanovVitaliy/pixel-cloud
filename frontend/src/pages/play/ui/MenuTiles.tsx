import {
  Activity,
  Film,
  Gamepad2,
  Maximize,
  Mic,
  MicOff,
  Minimize,
  Monitor,
  SlidersHorizontal,
  type LucideIcon,
} from 'lucide-react'
import type { FrameRate, Resolution, StatsLevel, useMicrophone } from '@/features/play'
import { tileSpans } from '../model/tiles'

export interface MenuControls {
  stats?: { level: StatsLevel; next: () => void }
  fullscreen?: { on: boolean; toggle: () => void }
  frameRate?: { value: FrameRate; next: () => void }
  resolution?: { value: Resolution; next: () => void }
  mic?: ReturnType<typeof useMicrophone>
  touch?: { shown: boolean; toggle: () => void; edit: () => void }
}

interface Tile {
  name: string
  value: string
  icon: LucideIcon
  act: () => void
  // Told by its colour too; none for a tile that opens something.
  on?: boolean
  title?: string
}

const STATS: Record<StatsLevel, string> = { off: 'Off', compact: 'Short', full: 'Full', diagnostics: 'All' }
const MIC = { off: 'Off', on: 'On', asking: 'Asking', denied: 'Not allowed' }

// tilesOf is what this device can switch during a game, in the order of how often it is needed.
function tilesOf({ stats, fullscreen, frameRate, resolution, mic, touch }: MenuControls): Tile[] {
  const tiles: Tile[] = []
  if (mic)
    tiles.push({
      name: 'Microphone',
      value: MIC[mic.state],
      icon: mic.state === 'on' ? Mic : MicOff,
      act: () => void mic.toggle(),
      on: mic.state === 'on',
      title: mic.state === 'denied' ? 'The browser did not give the microphone' : undefined,
    })
  if (stats)
    tiles.push({
      name: 'Stats',
      value: STATS[stats.level],
      icon: Activity,
      act: stats.next,
      on: stats.level !== 'off',
    })
  if (fullscreen)
    tiles.push({
      name: 'Full screen',
      value: fullscreen.on ? 'On' : 'Off',
      icon: fullscreen.on ? Minimize : Maximize,
      act: fullscreen.toggle,
      on: fullscreen.on,
    })
  if (frameRate)
    tiles.push({
      name: 'Frame rate',
      value: frameRate.value === 'auto' ? 'Auto' : `${frameRate.value} fps`,
      icon: Film,
      act: frameRate.next,
      on: frameRate.value !== 'auto',
      title:
        frameRate.value === 'auto'
          ? '60 fps, 30 only on a very slow network'
          : `${frameRate.value} fps whatever the network does`,
    })
  if (resolution)
    tiles.push({
      name: 'Resolution',
      value: resolution.value === 'auto' ? 'Auto' : '1080p',
      icon: Monitor,
      act: resolution.next,
      on: resolution.value !== 'auto',
      title: 'Takes effect from the next game',
    })
  if (touch) {
    tiles.push({
      name: 'Touch gamepad',
      value: touch.shown ? 'On' : 'Off',
      icon: Gamepad2,
      act: touch.toggle,
      on: touch.shown,
    })
    if (touch.shown) tiles.push({ name: 'Touch layout', value: 'Edit', icon: SlidersHorizontal, act: touch.edit })
  }
  return tiles
}

export function MenuTiles({ controls }: { controls: MenuControls }) {
  const tiles = tilesOf(controls)
  const spans = tileSpans(tiles.length)
  return (
    <div className="menu-tiles">
      {tiles.map(({ name, value, icon: Icon, act, on, title }, i) => (
        <button
          key={name}
          type="button"
          onClick={act}
          data-pad-action={
            name === 'Stats' || name === 'Frame rate' || name === 'Resolution'
              ? 'Change'
              : on === undefined
                ? 'Open'
                : 'Toggle'
          }
          aria-pressed={on}
          title={title}
          style={{ gridColumn: `span ${spans[i]}` }}
        >
          <Icon aria-hidden />
          <span>{name}</span>
          <b>{value}</b>
        </button>
      ))}
    </div>
  )
}
