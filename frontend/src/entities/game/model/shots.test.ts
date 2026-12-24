import { expect, it } from 'vitest'
import { gamePictures, screenshotsOf } from './shots'

const steam = (n: number) => `https://shared.steamstatic.com/app/1/ss_${n}ab.1920x1080.jpg`
const art = '//images.igdb.com/igdb/image/upload/t_thumb/ar1abc.jpg'
const oldArt = '//images.igdb.com/igdb/image/upload/t_thumb/pgrmxtckblxm3pfdu5hu.jpg'
const igdbShot = '//images.igdb.com/igdb/image/upload/t_thumb/sc7x2k.jpg'

// Art carries the game's logo and slogans, often cut by the frame.
it('puts the first art behind the page and no art in the carousel', () => {
  expect(gamePictures([steam(1), igdbShot, art, steam(2), oldArt])).toEqual({
    back: art,
    shots: [steam(1), igdbShot, steam(2)],
  })
})

it('fills a carousel of too few screenshots with the rest of the art', () => {
  expect(gamePictures([oldArt, steam(1), art])).toEqual({ back: oldArt, shots: [steam(1), art] })
})

it('takes the first screenshot for a game without art, and a single picture for both places', () => {
  expect(gamePictures([steam(1), steam(2)])).toEqual({ back: steam(1), shots: [steam(2)] })
  expect(gamePictures([steam(1)])).toEqual({ back: steam(1), shots: [steam(1)] })
  expect(gamePictures([])).toEqual({ back: undefined, shots: [] })
})

it('shows every screenshot and no art where nothing stands behind the page', () => {
  expect(screenshotsOf([art, steam(1), steam(2), oldArt, steam(3)])).toEqual([steam(1), steam(2), steam(3)])
  expect(screenshotsOf([art, steam(1)])).toEqual([art, steam(1)])
  expect(screenshotsOf(undefined)).toEqual([])
})
