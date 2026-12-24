import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { MemoryRouter } from 'react-router'
import { expect, it } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { Game } from '@/shared/api/types'
import { GameShelf } from './GameShelf'

const games = [...'abcdefg'].map((id) => ({ id, name: id, genres: [] }) as unknown as Game)

function Shelf() {
  const [selected, setSelected] = useState('a')
  return (
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <GameShelf
          games={games}
          selectedId={selected}
          states={new Map()}
          pageSize={5}
          onSelect={setSelected}
          onAhead={() => {}}
        />
      </MemoryRouter>
    </QueryClientProvider>
  )
}
const shown = () =>
  [...document.querySelectorAll('.home-cover')]
    .map((cover) => cover.getAttribute('aria-label') + (cover.getAttribute('aria-pressed') === 'true' ? '*' : ''))
    .join(' ')

it('always shows the chosen game: turning the shelf chooses one there', () => {
  render(<Shelf />)
  expect(shown()).toBe('a* b c d e')
  expect(screen.getByLabelText('Previous games')).toHaveProperty('disabled', true)
  fireEvent.click(screen.getByLabelText('Next games'))
  expect(shown()).toBe('f* g')
  expect(screen.getByLabelText('Next games')).toHaveProperty('disabled', true)
  fireEvent.click(screen.getByLabelText('g'))
  expect(shown()).toBe('f g*')
  fireEvent.click(screen.getByLabelText('Previous games'))
  expect(shown()).toBe('a* b c d e')
})
