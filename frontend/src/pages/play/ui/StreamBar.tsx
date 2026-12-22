import {
  Activity,
  ChevronLeft,
  Clock,
  Film,
  Gamepad2,
  Keyboard,
  Maximize,
  Mic,
  MicOff,
  Minimize,
  Monitor,
  SlidersHorizontal,
} from 'lucide-react'
import type { Ref } from 'react'
import { nextFrameRate, type FrameRate, type Resolution, type useMicrophone } from '@/features/play'
import { PadHint } from '@/shared/pad/PadHint'
import { Button } from '@/shared/ui'
import { formatCountdown } from '../model/useDemoCountdown'
import { IconButton } from './Overlay'

const textButton =
  'flex h-10 items-center gap-1.5 press rounded-[8px] px-3 text-sm font-semibold text-ink/85 transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/10 hover:text-ink active:bg-white/10'

export interface StreamBarProps {
  shown: boolean
  streaming: boolean
  tv: boolean
  onLeave: () => void
  demoLeftMs: number | null
  padMenu: boolean
  resume: Ref<HTMLButtonElement>
  onResume: () => void
  realPad: boolean
  micOffered: boolean
  mic: ReturnType<typeof useMicrophone>
  touch: { offered: boolean; shown: boolean; toggle: () => void }
  onEditTouch: () => void
  keyboard: boolean
  onType: () => void
  frameRate: FrameRate
  onFrameRate: () => void
  bigScreen: boolean
  resolution: Resolution
  onResolution: () => void
  statsAllowed: boolean
  showStats: boolean
  onStats: () => void
  fullscreen: boolean
  onFullscreen: () => void
}

// StreamBar is the row of controls over the top of the stream: Leave on the left, the stream's
// switches on the right. It fades out while playing; a held Start makes it the pad's menu.
export function StreamBar(p: StreamBarProps) {
  return (
    <div
      {...(p.padMenu ? { role: 'dialog', 'aria-modal': true, 'aria-label': 'Stream controls' } : {})}
      className={`absolute inset-x-0 top-0 flex items-center gap-2 max-sm:gap-1 bg-[linear-gradient(180deg,rgba(0,0,0,0.7),transparent)] p-4 transition-opacity duration-(--dur-slow) ease-out-expo ${
        p.shown ? 'opacity-100' : 'pointer-events-none opacity-0'
      }`}
    >
      {/* A phone keeps the icons of the bar and their names for the screen reader: the words would
          push the controls off its screen. */}
      <Button variant="quiet" className="text-ink max-sm:px-2.5" onClick={p.onLeave}>
        <ChevronLeft className="size-4" aria-hidden /> <span className="max-sm:sr-only">Leave</span>
      </Button>
      {p.demoLeftMs !== null && (
        <span
          title="Demo sessions run for up to 5 minutes"
          className="tabular inline-flex h-9 items-center gap-1.5 rounded-[8px] bg-black/55 px-3 font-sans text-xs font-semibold text-ember"
        >
          <Clock className="size-3.5" aria-hidden />
          {formatCountdown(p.demoLeftMs)}
        </span>
      )}
      {p.padMenu ? (
        <Button ref={p.resume} variant="quiet" className="text-ink max-sm:px-2.5" data-pad-close onClick={p.onResume}>
          <Gamepad2 className="size-4" aria-hidden /> <span className="max-sm:sr-only">Back to game</span>
          <PadHint label="B" />
        </Button>
      ) : (
        p.streaming &&
        p.realPad && <span className="text-xs text-ink/60 max-sm:hidden">Hold Start for these buttons</span>
      )}
      <div className="ml-auto flex items-center gap-1">
        {p.streaming && p.micOffered && (
          <IconButton
            label={
              p.mic.state === 'on'
                ? 'Microphone on: turn it off'
                : p.mic.state === 'denied'
                  ? 'The browser did not give the microphone'
                  : 'Turn the microphone on'
            }
            onClick={() => void p.mic.toggle()}
          >
            {p.mic.state === 'on' ? <Mic className="size-[18px] text-ember" /> : <MicOff className="size-[18px]" />}
          </IconButton>
        )}
        {p.touch.offered && (
          <IconButton
            label={p.touch.shown ? 'Hide the touch gamepad' : 'Show the touch gamepad'}
            onClick={p.touch.toggle}
          >
            <Gamepad2 className={`size-[18px] ${p.touch.shown ? 'text-ember' : ''}`} />
          </IconButton>
        )}
        {p.touch.offered && p.touch.shown && (
          <IconButton label="Edit the touch gamepad" onClick={p.onEditTouch}>
            <SlidersHorizontal className="size-[18px]" />
          </IconButton>
        )}
        {p.streaming && !p.tv && !p.keyboard && (
          <IconButton label="Type text" onClick={p.onType}>
            <Keyboard className="size-[18px]" />
          </IconButton>
        )}
        {p.streaming && !p.tv && (
          <button
            type="button"
            onClick={p.onFrameRate}
            title={
              p.frameRate === 'auto'
                ? 'Auto: 60 fps, 30 only on a very slow network. Switch to 30.'
                : `${p.frameRate} fps: kept whatever the network does. Switch to ${nextFrameRate(p.frameRate) === 'auto' ? 'auto' : `${nextFrameRate(p.frameRate)} fps`}.`
            }
            className={`${textButton} max-sm:px-2`}
          >
            <Film className="size-4" aria-hidden />
            <span>
              {p.frameRate === 'auto' ? 'Auto' : p.frameRate}
              <span className="max-sm:hidden"> fps</span>
            </span>
          </button>
        )}
        {p.streaming && !p.tv && p.bigScreen && (
          <button
            type="button"
            onClick={p.onResolution}
            title={
              p.resolution === 'auto'
                ? 'Auto: 1440p on this screen where the station allows it. Switch to 1080p from the next game.'
                : '1080p: a lighter stream. Switch to auto from the next game.'
            }
            className={textButton}
          >
            <Monitor className="size-4" aria-hidden />
            {p.resolution === 'auto' ? 'Auto res' : '1080p'}
          </button>
        )}
        {p.statsAllowed && (
          <IconButton label={p.showStats ? 'Hide stats' : 'Show stats'} onClick={p.onStats}>
            <Activity className="size-[18px]" />
          </IconButton>
        )}
        {!p.tv && (
          <IconButton label={p.fullscreen ? 'Exit full screen' : 'Full screen'} onClick={p.onFullscreen}>
            {p.fullscreen ? <Minimize className="size-[18px]" /> : <Maximize className="size-[18px]" />}
          </IconButton>
        )}
      </div>
    </div>
  )
}
