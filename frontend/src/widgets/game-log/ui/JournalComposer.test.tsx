import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { Entry } from '@/entities/journal'
import { JournalComposer } from './JournalComposer'

afterEach(cleanup)

const open = (note?: Entry) => {
  const onSave = vi.fn()
  render(
    <JournalComposer
      note={note}
      shots={['data:own', 'data:last']}
      playedMs={7_200_000}
      onSave={onSave}
      onCancel={() => {}}
    />,
  )
  return onSave
}

it('opens a note with what it was saved with and gives back what was changed', () => {
  const onSave = open({ id: 'n', shelf: 's', kind: 'note', at: 1, text: 'Met the smith', playedMs: 7_200_000 })
  const words = screen.getByRole('textbox', { name: 'Note' })
  expect(words).toHaveProperty('value', 'Met the smith')
  expect(screen.queryByRole('button', { name: 'Screenshot 1' })).toBeNull()
  fireEvent.change(words, { target: { value: 'Met the smith twice ' } })
  fireEvent.click(screen.getByRole('button', { name: 'Screenshot' }))
  fireEvent.click(screen.getByRole('button', { name: 'Screenshot 2' }))
  fireEvent.click(screen.getByRole('button', { name: 'Save note' }))
  expect(onSave).toHaveBeenCalledWith({
    text: 'Met the smith twice',
    left: false,
    shots: ['data:last'],
    playedMs: 7_200_000,
  })
})

it('starts a new note empty, with the picture of the last session on', () => {
  open()
  expect(screen.getByRole('textbox', { name: 'Note' })).toHaveProperty('value', '')
  expect(screen.getByRole('button', { name: 'Screenshot 1', pressed: true })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Save note' })).toHaveProperty('disabled', true)
})
