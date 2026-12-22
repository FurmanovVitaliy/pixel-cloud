import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { PlaySection } from './PlayerStats'

afterEach(cleanup)

const px = (cls: string, prefix: string) => {
  const m = cls.split(' ').find((c) => c.startsWith(prefix))
  if (!m) return null
  const arb = /\[(\d+)px\]/.exec(m)
  return arb ? Number(arb[1]) : Number(m.slice(prefix.length)) * 4
}

// In one column the badges wrap round the middle. On an iPhone XS (375px, a 335px column) three
// badges of 104px with 16px gaps needed 344px, so the row broke into two and seven badges made a
// long strip.
it('fits three badges a row in the narrowest phone column', () => {
  render(
    <PlaySection
      games={[]}
      stats={{
        playedMs: 0,
        hostedMs: 0,
        sessions: 0,
        favoriteGameId: '',
        last: null,
        guests: 0,
        points: 0,
        badges: ['first-session', 'player-10h', 'player-100h'].map((id) => ({
          id,
          progress: 0,
          goal: 1,
          earned: false,
          reward: 10,
        })),
      }}
    />,
  )
  const item = screen.getAllByRole('listitem')[0]!
  const list = item.parentElement!
  const width = px(item.className, 'max-lg:w-')!
  const gap = px(list.className, 'max-lg:gap-x-') ?? px(list.className, 'gap-')!
  expect(3 * width + 2 * gap).toBeLessThanOrEqual(335)
})
