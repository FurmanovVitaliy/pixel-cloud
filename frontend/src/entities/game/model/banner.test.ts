import { renderHook, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { useBanner } from './banner'

function serve(has: (url: string) => boolean) {
  const asked: string[] = []
  vi.stubGlobal(
    'Image',
    class {
      onload?: () => void
      onerror?: () => void
      set src(url: string) {
        asked.push(url.split('/apps/')[1]!)
        queueMicrotask(() => (has(url) ? this.onload?.() : this.onerror?.()))
      }
    },
  )
  return asked
}
afterEach(() => vi.unstubAllGlobals())

it('takes the double size on a large screen, and the usual one where there is no double', async () => {
  vi.stubGlobal('innerWidth', 2560)
  const asked = serve((url) => !url.includes('/11/library_hero_2x'))
  const { result, rerender } = renderHook(({ id }) => useBanner(id), { initialProps: { id: 10 } })
  expect(result.current).toBeUndefined()
  await waitFor(() => expect(result.current?.url).toContain('/10/library_hero_2x.jpg'))
  rerender({ id: 11 })
  await waitFor(() => expect(result.current?.url).toContain('/11/library_hero.jpg'))
  expect(asked).toEqual(['10/library_hero_2x.jpg', '11/library_hero_2x.jpg', '11/library_hero.jpg'])
})

it('gives a page that only takes its colour the usual size, or the double that is already here', async () => {
  vi.stubGlobal('innerWidth', 2560)
  const asked = serve(() => true)
  const colour = renderHook(({ id }) => useBanner(id, false), { initialProps: { id: 20 } })
  await waitFor(() => expect(colour.result.current?.url).toContain('/20/library_hero.jpg'))
  const whole = renderHook(() => useBanner(21))
  await waitFor(() => expect(whole.result.current?.url).toContain('/21/library_hero_2x.jpg'))
  colour.rerender({ id: 21 })
  expect(colour.result.current?.url).toContain('/21/library_hero_2x.jpg')
  expect(asked).toEqual(['20/library_hero.jpg', '21/library_hero_2x.jpg'])
})

it('says there is none without a Steam game or a picture', async () => {
  serve(() => false)
  expect(renderHook(() => useBanner()).result.current).toBeNull()
  const { result } = renderHook(() => useBanner(12))
  await waitFor(() => expect(result.current).toBeNull())
})
