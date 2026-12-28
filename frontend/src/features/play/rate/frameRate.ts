import { onTvApp } from '@/shared/lib/tvApp'

// The frame rate the player asks the station for. 30 gives each frame twice the bits of the same
// bitrate; on the TV over Wi-Fi it showed sharper and smoother than 60.
// Auto leaves it to the station: 60 over its least bitrate, 30 under it — the full rate is
// the smaller delay, 53 ms from capture to the screen against 78 at 30; 60 keeps
// the full rate down to the station's least too.
export type FrameRate = '30' | '60' | 'auto'

const KEY = 'pixelcloud.frameRate'
const RATES: readonly FrameRate[] = ['30', '60', 'auto']

// Unchosen: 30 on the TV, elsewhere auto — the service picks the rate for the bitrate the path
// holds, and a player who wants 60 at any picture chooses it.
const fallback = (): FrameRate => (onTvApp() ? '30' : 'auto')

export function loadFrameRate(): FrameRate {
  try {
    const saved = localStorage.getItem(KEY)
    return RATES.find((r) => r === saved) ?? fallback()
  } catch {
    return fallback()
  }
}

export function saveFrameRate(rate: FrameRate): void {
  try {
    localStorage.setItem(KEY, rate)
  } catch {
    // A private window keeps the choice for this page only.
  }
}

export function nextFrameRate(rate: FrameRate): FrameRate {
  return RATES[(RATES.indexOf(rate) + 1) % RATES.length] ?? fallback()
}

// fpsChoice is the choice as the bitrate message carries it (station-node text_input.go).
export function fpsChoice(rate: FrameRate): 'low' | 'full' | undefined {
  return rate === '30' ? 'low' : rate === '60' ? 'full' : undefined
}
