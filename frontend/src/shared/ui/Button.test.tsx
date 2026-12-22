import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it } from 'vitest'
import { Button, ButtonLink } from './Button'
import { chipClass, fileLinkClass, outLinkClass, quietLinkClass, textLinkClass } from './classes'
import css from '@/app/styles/utilities.css?raw'

afterEach(cleanup)

// Every button has a fixed height: a label broken onto a second line spills out of it (the Steam
// notice's "Privacy settings" and "Check again" on a phone did). A narrow row wraps the buttons.
it('never breaks the label of a button', () => {
  const router = createMemoryRouter([
    {
      path: '/',
      element: (
        <>
          {(['primary', 'outline', 'ghost', 'quiet'] as const).map((v) => (
            <Button key={v} variant={v}>
              {v} label
            </Button>
          ))}
          <ButtonLink to="/x">link label</ButtonLink>
        </>
      ),
    },
  ])
  render(<RouterProvider router={router} />)
  for (const el of [...screen.getAllByRole('button'), screen.getByRole('link')])
    expect(el.className.split(' ')).toContain('whitespace-nowrap')
  for (const c of [fileLinkClass, outLinkClass]) expect(c.split(' ')).toContain('whitespace-nowrap')
  // A link set as a button answers the press like one.
  expect(outLinkClass.split(' ')).toContain('press')
})

// A text link under a form was 18px tall on a phone and changed its colour at once: it keeps a
// finger-sized target around its words and fades its colour like the buttons.
it('gives text links a finger-sized target and a colour transition', () => {
  for (const c of [textLinkClass, quietLinkClass]) {
    expect(c.split(' ')).toContain('hit-area')
    expect(c.split(' ')).toContain('transition-colors')
  }
})

// The 36px controls were 36px under a finger too. On a touch screen they reach 44px with 4px of
// unseen target above and below (tap-44), which meets but never overlaps a neighbour 8px away.
it('gives the 36px controls a 44px target under a finger', () => {
  const router = createMemoryRouter([{ path: '/', element: <Button variant="quiet">Quiet</Button> }])
  render(<RouterProvider router={router} />)
  expect(screen.getByRole('button').className.split(' ')).toContain('tap-44')
  for (const c of [chipClass(false), fileLinkClass]) expect(c.split(' ')).toContain('tap-44')
  expect(css).toMatch(/@utility tap-44 {\s*@media \(pointer: coarse\) {[^}]*&::before {[^}]*inset: -4px 0;/)
})
