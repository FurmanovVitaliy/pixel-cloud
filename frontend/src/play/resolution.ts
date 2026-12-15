// The picture the player asks for at a game's start. Auto sends the screen
// as it is, and the station gives 1440p to one of 2560x1440 or more where its owner allows it
// (station-node service.go — sizeFor); 1080p sends no more than 1920x1080, for a player who wants the
// lighter stream. The session's size is set when it starts: a change takes the next game.
export type Resolution = 'auto' | '1080'

const KEY = 'pixelcloud.resolution'
const CHOICES: readonly Resolution[] = ['auto', '1080']

export function loadResolution(): Resolution {
  try {
    const saved = localStorage.getItem(KEY)
    return CHOICES.find((r) => r === saved) ?? 'auto'
  } catch {
    return 'auto'
  }
}

export function saveResolution(choice: Resolution): void {
  try {
    localStorage.setItem(KEY, choice)
  } catch {
    // A private window keeps the choice for this page only.
  }
}

export function nextResolution(choice: Resolution): Resolution {
  return CHOICES[(CHOICES.indexOf(choice) + 1) % CHOICES.length] ?? 'auto'
}

// largeScreen tells a screen the station may give 1440p: the choice means nothing on a smaller one.
export function largeScreen(width: number, height: number): boolean {
  return Math.max(width, height) >= 2560 && Math.min(width, height) >= 1440
}

// screenToSend is the screen's size in pixels as the start of a game sends it.
export function screenToSend(width: number, height: number, choice: Resolution): [number, number] {
  if (choice === 'auto') return [width, height]
  return width >= height
    ? [Math.min(width, 1920), Math.min(height, 1080)]
    : [Math.min(width, 1080), Math.min(height, 1920)]
}

// screenPixels is this device's screen in pixels, not CSS pixels.
export function screenPixels(): [number, number] {
  return [
    Math.round(window.screen.width * window.devicePixelRatio),
    Math.round(window.screen.height * window.devicePixelRatio),
  ]
}
