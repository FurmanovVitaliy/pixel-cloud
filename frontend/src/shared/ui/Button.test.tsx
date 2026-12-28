import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it } from 'vitest'
import { Button, ButtonLink } from './Button'
import { chipClass, textLinkClass } from './classes'
import css from '@/app/styles/utilities.css?raw'
import tokens from '@/app/styles/tokens.css?raw'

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
})

// A text link under a form was 18px tall on a phone and changed its colour at once: it keeps a
// finger-sized target around its words and fades its colour like the buttons.
it('gives text links a finger-sized target and a colour transition', () => {
  expect(textLinkClass.split(' ')).toContain('hit-area')
  expect(textLinkClass.split(' ')).toContain('transition-colors')
})

// Every button is drawn 36px high. On a touch screen it reaches 44px with an unseen target around it
// (tap-44, --reach), which meets but never overlaps a neighbour 8px away.
it('gives every button one height and a 44px target under a finger', () => {
  const variants = ['primary', 'outline', 'ghost', 'quiet'] as const
  const router = createMemoryRouter([
    {
      path: '/',
      element: variants.map((v) => (
        <Button key={v} variant={v}>
          {v}
        </Button>
      )),
    },
  ])
  render(<RouterProvider router={router} />)
  for (const classes of [...screen.getAllByRole('button').map((b) => b.className), chipClass(false)])
    expect(classes.split(' ')).toEqual(expect.arrayContaining(['h-(--btn)', 'tap-44']))
  expect(tokens).toMatch(/--btn: 36px;/)
  expect(tokens).toMatch(/--reach: min\(0px, \(100% - 44px\) \/ 2\);/)
  expect(css).toMatch(/@utility tap-44 {\s*@media \(pointer: coarse\) {[^}]*&::before {[^}]*inset: var\(--reach\);/)
})
