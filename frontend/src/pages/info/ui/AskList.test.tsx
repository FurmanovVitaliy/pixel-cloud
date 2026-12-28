import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { AskList } from './AskList'

afterEach(cleanup)

const opened = () => [...document.querySelectorAll('details[open] summary')].map((s) => s.textContent)

it('keeps one text open, and closes it at a second press', async () => {
  function List() {
    const [open, setOpen] = useState('One')
    return (
      <AskList
        items={[
          ['One', 'first'],
          ['Two', ['second', 'third']],
        ]}
        open={open}
        onOpen={setOpen}
      />
    )
  }
  render(<List />)
  expect(opened()).toEqual(['One'])
  fireEvent.click(screen.getByText('Two'))
  await waitFor(() => expect(opened()).toEqual(['Two']))
  fireEvent.click(screen.getByText('Two'))
  await waitFor(() => expect(opened()).toEqual([]))
})

// The Steam questions come later than the page and go first. The text open from the start counted
// as the reader's pick, so the list stayed open in its middle.
it('does not take the text open from the start for a pick', async () => {
  const pick = vi.fn()
  const list = (open: string) => (
    <AskList
      items={[
        ['One', 'first'],
        ['Two', 'second'],
      ]}
      open={open}
      onOpen={pick}
    />
  )
  const { rerender } = render(list('One'))
  await new Promise((done) => setTimeout(done, 20))
  rerender(list('Two'))
  await waitFor(() => expect(opened()).toEqual(['Two']))
  await new Promise((done) => setTimeout(done, 20))
  expect(pick).not.toHaveBeenCalled()
})
