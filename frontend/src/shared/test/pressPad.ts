import { act } from '@testing-library/react'
import { answer } from '@/shared/pad/bindings'
import type { PadButton } from '@/shared/pad/reader'

// pressPad presses a button of the gamepad and lets it go: whoever bound it on the page answers.
export function pressPad(button: PadButton) {
  act(() => {
    answer({ button, phase: 'down' }, () => {})
    answer({ button, phase: 'up' }, () => {})
  })
}
