// Background clips of the home page, prepared by scripts/prepare-hero.sh into public/hero/.
export interface Slide {
  video: string
  poster: string
  game: string
}

export const SLIDES: Slide[] = [
  { video: '/hero/trailers.webm', poster: '/hero/trailers.jpg', game: 'Game trailers' },
  { video: '/hero/elden-ring.webm', poster: '/hero/elden-ring.jpg', game: 'Elden Ring' },
  { video: '/hero/last-of-us.webm', poster: '/hero/last-of-us.jpg', game: 'The Last of Us' },
  { video: '/hero/witcher.webm', poster: '/hero/witcher.jpg', game: 'The Witcher' },
]

// How long a clip plays before the next one fades in: the whole 30 s clip, no more.
export const SLIDE_MS = 30_000

export const nextSlide = (i: number, count: number) => (i + 1) % count
