import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ScreenshotCarousel } from './ScreenshotCarousel'

afterEach(cleanup)

beforeEach(() => {
  window.matchMedia = ((query: string) => ({ matches: false, media: query })) as unknown as typeof window.matchMedia
})

const images = Array.from({ length: 10 }, (_, i) => `https://example.test/shot-${i}.jpg`)
const shown = (container: HTMLElement) =>
  Array.from(container.querySelectorAll('img[data-shot]')).map((img) => img.getAttribute('src'))

// Each shot is a full-size picture held decoded: a tablet that opened a few games with all ten in
// the page ran out of memory and reloaded the site.
it('keeps only the shown shot and its neighbours in the page, not all ten', () => {
  const { container } = render(<ScreenshotCarousel images={images} title="Game" />)

  expect(shown(container)).toEqual([images[0], images[1], images[9]])

  act(() => fireEvent.click(screen.getByRole('button', { name: 'Screenshot 6' })))
  // The one it left stays while it fades out.
  expect(shown(container)).toEqual([images[0], images[4], images[5], images[6]])
})

// The pointer on the shot pauses it: the dot must keep showing how much time is left, and the shot
// must carry on from there once the pointer leaves, not start its time over.
it('holds the progress and the time left while the pointer is on the shot', () => {
  vi.useFakeTimers()
  try {
    const { container } = render(<ScreenshotCarousel images={images} title="Game" />)
    const section = screen.getByRole('region', { name: 'Game screenshots' })
    const bar = () => container.querySelector<HTMLElement>('[data-progress]')
    const current = () => screen.getByRole('button', { current: true }).getAttribute('aria-label')

    act(() => vi.advanceTimersByTime(3000))
    act(() => fireEvent.pointerEnter(section))
    expect(bar()?.style.animationName).toBe('carousel-progress')
    expect(bar()?.style.animationPlayState).toBe('paused')

    act(() => vi.advanceTimersByTime(10_000))
    expect(current()).toBe('Screenshot 1')

    act(() => fireEvent.pointerLeave(section))
    expect(bar()?.style.animationPlayState).toBe('running')
    act(() => vi.advanceTimersByTime(1900))
    expect(current()).toBe('Screenshot 1')
    act(() => vi.advanceTimersByTime(200))
    expect(current()).toBe('Screenshot 2')
  } finally {
    vi.useRealTimers()
  }
})
