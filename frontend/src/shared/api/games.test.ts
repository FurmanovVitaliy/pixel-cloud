import { expect, it } from 'vitest'
import { sized } from './games'

// A strip of nine thumbnails loaded five megabytes: Steam's screenshots stayed at their full size.
it('gives the small copy of a screenshot for a thumbnail, whoever keeps it', () => {
  const steam = 'https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/1/ab12/ss_ab12.1920x1080.jpg?t=1'
  expect(sized(steam, 'screenshot_med')).toBe(steam.replace('1920x1080', '600x338'))
  expect(sized(steam, '1080p')).toBe(steam)
  expect(sized('//images.igdb.com/igdb/image/upload/t_thumb/ar1.jpg', 'screenshot_med')).toBe(
    'https://images.igdb.com/igdb/image/upload/t_screenshot_med/ar1.jpg',
  )
})
