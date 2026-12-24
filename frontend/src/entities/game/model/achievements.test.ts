import { expect, it } from 'vitest'
import { listAchievements, rarityOf } from './achievements'

const items = [
  { name: 'Common locked', rarity: 40 },
  { name: 'Old', unlocked: true, unlockedAt: 5, rarity: 60 },
  { name: 'Rare locked', description: 'Kill the prince', rarity: 3 },
  { name: 'New', unlocked: true, unlockedAt: 9, rarity: 13.3 },
  { name: 'Unknown share' },
]
const names = (...args: Parameters<typeof listAchievements>) => listAchievements(...args).map((a) => a.name)

it('puts the newest unlocked first and the likeliest locked next', () => {
  expect(names(items)).toEqual(['New', 'Old', 'Common locked', 'Rare locked', 'Unknown share'])
  expect(names(items, 'Locked')).toEqual(['Common locked', 'Rare locked', 'Unknown share'])
})

it('sorts by rarity and searches names and descriptions', () => {
  expect(names(items, 'All', 'Rarest first')).toEqual(['Rare locked', 'New', 'Common locked', 'Old', 'Unknown share'])
  expect(names(items, 'All', 'Recent first', 'PRINCE')).toEqual(['Rare locked'])
})

it('names the share of players', () => {
  expect([2, 13.3, 15, 60].map(rarityOf)).toEqual(['Very rare', 'Rare', 'Uncommon', 'Common'])
})
