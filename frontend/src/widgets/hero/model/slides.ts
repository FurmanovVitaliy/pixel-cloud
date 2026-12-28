// Background clips of the home page, prepared by scripts/prepare-hero.sh into public/hero/: each in
// 1080p and, for a phone, a lighter 720p one (small).
export interface Slide {
  video: string
  small: string
  poster: string
  game: string
}

const slide = (name: string, game: string): Slide => ({
  video: `/hero/${name}.webm`,
  small: `/hero/${name}-720.webm`,
  poster: `/hero/${name}.jpg`,
  game,
})

export const SLIDES: Slide[] = [
  slide('elden-ring-reveal', 'Elden Ring'),
  slide('last-of-us', 'The Last of Us'),
  slide('witcher', 'The Witcher'),
  slide('elden-ring', 'Elden Ring'),
]

// A phone, held either way: its short side is under 600 px. It plays the lighter clips; a tablet
// and anything larger show the 1080p ones.
export const phoneScreen = (s: { width: number; height: number } = window.screen) => Math.min(s.width, s.height) < 600

// How long a clip plays before the next one fades in: the whole 30 s clip, no more.
export const SLIDE_MS = 30_000

export const nextSlide = (i: number, count: number) => (i + 1) % count
